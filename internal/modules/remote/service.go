package remote

import (
	"context"
	"net/netip"
	"regexp"
	"sync"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/ssh"
	"gorm.io/gorm"
	"sslplatform/internal/modules/certificate"
	"sslplatform/internal/platform/database"
	"sslplatform/internal/platform/domain"
	"sslplatform/internal/platform/errors"
	"sslplatform/internal/platform/netguard"
	"sslplatform/internal/platform/response"
	"sslplatform/internal/platform/routing"
)

type Resource struct {
	repo  Repository
	certs *certificate.Repository
	locks sync.Map
}
type Request struct {
	ID            uint   `json:"id"`
	Name          string `json:"name"`
	Host          string `json:"host"`
	User          string `json:"user"`
	Port          int    `json:"port"`
	Site          string `json:"site"`
	Fingerprint   string `json:"fingerprint"`
	PrivateKey    string `json:"privateKey"`
	CertificateID uint   `json:"certificateId"`
}

func Register(r routing.Router, db *gorm.DB, certs *certificate.Repository) {
	s := &Resource{repo: Repository{db}, certs: certs}
	add := func(action, title string, h gin.HandlerFunc) {
		r.Protected(routing.Meta{Resource: "remote", Action: "manage", Path: "/remote/" + action, Summary: title}, h)
	}
	add("list", "服务器列表", routing.Action(s.List))
	add("save", "保存服务器", routing.Action(s.Save))
	for _, action := range []string{"test", "deploy", "delete"} {
		add(action, map[string]string{"test": "验证 SSH 连接", "deploy": "远程部署", "delete": "删除服务器"}[action], routing.Action(func(ctx context.Context, in *Request) (response.Response[string], error) {
			return s.run(ctx, in, action)
		}))
	}
}
func (s *Resource) List(ctx context.Context, _ *Request) (response.Response[[]Server], error) {
	scope, err := domain.Must(ctx)
	if err != nil {
		return response.Response[[]Server]{}, err
	}
	rows, err := s.repo.list(ctx, scope.TenantID)
	return response.Success(rows), err
}

var login = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_-]{0,63}$")
var pin = regexp.MustCompile("^SHA256:[a-zA-Z0-9+/]{43}$")

func (s *Resource) Save(ctx context.Context, in *Request) (response.Response[Server], error) {
	var empty response.Response[Server]
	scope, err := domain.Must(ctx)
	if err != nil {
		return empty, err
	}
	ip, e := netip.ParseAddr(in.Host)
	if e != nil || !netguard.PublicIP(ip) || in.Name == "" || len(in.Name) > 180 || in.Port < 1 || in.Port > 65535 || !netguard.ValidHost(in.Site) || !login.MatchString(in.User) || !pin.MatchString(in.Fingerprint) {
		return empty, apperror.New(400, "请检查名称、公网 IP、端口、账号、站点域名和 SSH 主机指纹")
	}
	row := Server{TenantID: scope.TenantID, Name: in.Name, Host: in.Host, User: in.User, Site: in.Site, Port: in.Port, Fingerprint: in.Fingerprint}
	if in.ID != 0 {
		old, err := s.repo.get(ctx, scope.TenantID, in.ID)
		if err != nil {
			return empty, err
		}
		row.Record = old.Record
		if old.Host == row.Host && old.Port == row.Port && old.User == row.User && old.Fingerprint == row.Fingerprint {
			row.PrivateKey = old.PrivateKey
		}
	}
	if in.PrivateKey != "" || row.PrivateKey == "" {
		if _, err = ssh.ParsePrivateKey([]byte(in.PrivateKey)); err != nil {
			return empty, apperror.New(400, "请提供有效的专用 SSH 私钥，变更连接时需重新填写")
		}
		row.PrivateKey = in.PrivateKey
		if err = database.Seal(s.repo.db, row.TenantID, "ssh", &row.PrivateKey); err != nil {
			return empty, err
		}
	}
	err = s.repo.save(ctx, &row)
	return response.Success(row), err
}
func (s *Resource) run(ctx context.Context, in *Request, action string) (response.Response[string], error) {
	var empty response.Response[string]
	scope, err := domain.Must(ctx)
	if err != nil {
		return empty, err
	}
	row, err := s.repo.get(ctx, scope.TenantID, in.ID)
	if err != nil {
		return empty, err
	}
	if _, busy := s.locks.LoadOrStore(row.Fingerprint, true); busy {
		return empty, apperror.New(409, "该主机正在操作中")
	}
	defer s.locks.Delete(row.Fingerprint)
	if action == "delete" {
		return response.Success("已删除"), s.repo.remove(ctx, row)
	}
	if err = database.Unseal(s.repo.db, row.TenantID, "ssh", &row.PrivateKey); err != nil {
		return empty, err
	}
	signer, err := ssh.ParsePrivateKey([]byte(row.PrivateKey))
	if err != nil {
		return empty, apperror.New(400, "请更新 SSH 私钥")
	}
	var b *bundle
	result := "SSH 验证成功"
	if action == "deploy" {
		c, err := s.certs.GetCertificate(ctx, scope.TenantID, in.CertificateID)
		if err != nil {
			return empty, err
		}
		b = &bundle{row.Site, c.CertPEM, c.KeyPEM, c.IssuerPEM}
		if err = b.validate(); err != nil {
			return empty, apperror.New(400, err.Error())
		}
		result = "部署并验证成功 · " + c.Name
	}
	err = connect(ctx, row, signer, b)
	if err != nil {
		result = "SSH 连接失败，请检查网络、指纹及凭据"
		if b != nil {
			result = "远程部署未确认，请检查 SSH、接收端及 TLS 验证结果"
		}
	}
	if e := s.repo.record(row, result, err != nil && b != nil); e != nil {
		return empty, e
	}
	if err != nil {
		return empty, apperror.New(502, result)
	}
	return response.Success(result), nil
}
