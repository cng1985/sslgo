package certificate

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"software.sslmate.com/src/go-pkcs12"

	"sslplatform/internal/platform/database"
	"sslplatform/internal/platform/domain"
	"sslplatform/internal/platform/errors"
	"sslplatform/internal/platform/response"
)

type Version struct {
	domain.Record
	TenantID      uint       `json:"-" gorm:"uniqueIndex:version_material"`
	CertificateID uint       `json:"certificateId" gorm:"uniqueIndex:version_material"`
	Fingerprint   string     `json:"fingerprint" gorm:"uniqueIndex:version_material"`
	NotBefore     *time.Time `json:"notBefore"`
	NotAfter      *time.Time `json:"notAfter"`
	KeyType       string     `json:"keyType"`
	DomainsJSON   string     `json:"-"`
	CertPEM       string     `json:"-"`
	KeyPEM        string     `json:"-"`
	IssuerPEM     string     `json:"-"`
}

func archive(tx *gorm.DB, c *Certificate) error {
	if c.KeyPEM == "" || c.CertPEM == "" || c.Fingerprint == "" {
		return nil
	}
	v := Version{TenantID: c.TenantID, CertificateID: c.ID, Fingerprint: c.Fingerprint, KeyType: c.KeyType, DomainsJSON: c.DomainsJSON, NotBefore: c.NotBefore, NotAfter: c.NotAfter, CertPEM: c.CertPEM, KeyPEM: c.KeyPEM, IssuerPEM: c.IssuerPEM}
	if err := database.Seal(tx, c.TenantID, "version", &v.KeyPEM); err != nil {
		return err
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&v).Error
}

type CertificateImportRequest struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	CertPEM  string `json:"certPem"`
	KeyPEM   string `json:"keyPem"`
	Format   string `json:"format"`
	Content  string `json:"content"`
	Password string `json:"password"`
	NginxID  uint   `json:"nginxDataSourceId"`
}

type VersionRequest struct {
	ID        uint `json:"id"`
	VersionID uint `json:"versionId"`
}

func materialFromImport(req *CertificateImportRequest) (*Certificate, error) {
	if len(req.CertPEM) > 2<<20 || len(req.KeyPEM) > 2<<20 || len(req.Content) > base64.StdEncoding.EncodedLen(2<<20) {
		return nil, apperror.New(400, "文件超过 2 MiB")
	}
	certText, keyText := req.CertPEM, req.KeyPEM
	if req.Format == "pfx" || req.Format == "zip" {
		data, err := base64.StdEncoding.DecodeString(req.Content)
		if err != nil {
			return nil, apperror.New(400, "文件编码无效")
		}
		if req.Format == "pfx" {
			key, leaf, chain, err := pkcs12.DecodeChain(data, req.Password)
			if err != nil {
				return nil, apperror.New(400, "PFX 文件或密码错误")
			}
			certText = encodeCerts(append([]*x509.Certificate{leaf}, chain...))
			keyText, err = marshalKeyPEM(key)
			if err != nil {
				return nil, err
			}
		} else {
			z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil || len(z.File) > 32 {
				return nil, apperror.New(400, "ZIP 无效或超过 32 个文件")
			}
			var buf bytes.Buffer
			for _, f := range z.File {
				switch strings.ToLower(filepath.Ext(f.Name)) {
				case ".key", ".pem", ".crt", ".cer":
				default:
					continue
				}
				in, e := f.Open()
				if e != nil {
					return nil, apperror.New(400, "无法打开 ZIP 条目")
				}
				_, e = io.Copy(&buf, io.LimitReader(in, int64((2<<20)+1-buf.Len())))
				in.Close()
				if e != nil || buf.Len() >= 2<<20 {
					return nil, apperror.New(400, "ZIP 内容损坏或解压后超过 2 MiB")
				}
				buf.WriteByte('\n')
			}
			certText, keyText = buf.String(), buf.String()
		}
	} else if req.Format != "" && req.Format != "pem" {
		return nil, apperror.New(400, "不支持的格式")
	}
	var keyBlock *pem.Block
	for rest := []byte(keyText); len(rest) > 0; {
		block, tail := pem.Decode(rest)
		if block == nil {
			break
		}
		rest = tail
		if strings.HasSuffix(block.Type, "PRIVATE KEY") {
			if keyBlock != nil {
				return nil, apperror.New(400, "每次请仅导入一张证书和一个私钥")
			}
			keyBlock = block
		}
	}
	if keyBlock == nil {
		return nil, apperror.New(400, "缺少私钥")
	}
	key, err := parsePrivateKey(string(pem.EncodeToMemory(keyBlock)))
	if err != nil {
		return nil, apperror.New(400, "私钥无效，请使用未加密 PEM 或 PFX")
	}
	certs, err := parseCertificates(certText)
	if err != nil {
		return nil, apperror.New(400, "证书格式错误")
	}
	leaf, chain, err := splitLeaf(certs, key)
	if err != nil || leaf.IsCA {
		return nil, apperror.New(400, "需要与私钥匹配的站点证书")
	}
	if time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) {
		return nil, apperror.New(400, "证书尚未生效或已过期")
	}
	if len(leaf.ExtKeyUsage) > 0 && !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageServerAuth) && !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageAny) {
		return nil, apperror.New(400, "证书不支持服务端认证")
	}
	ordered := []*x509.Certificate{leaf}
	for len(chain) > 0 {
		parent := slices.IndexFunc(chain, func(c *x509.Certificate) bool {
			return bytes.Equal(leaf.RawIssuer, c.RawSubject) && leaf.CheckSignatureFrom(c) == nil
		})
		if parent < 0 {
			return nil, apperror.New(400, "证书链含无关证书或签名不匹配")
		}
		leaf = chain[parent]
		ordered = append(ordered, leaf)
		chain = slices.Delete(chain, parent, parent+1)
	}
	leaf = ordered[0]
	names, err := normalizeDomains(leaf.DNSNames)
	if err != nil {
		return nil, err
	}
	domains, err := encodeDomains(names)
	if err != nil {
		return nil, err
	}
	private, err := marshalKeyPEM(key)
	if err != nil {
		return nil, err
	}
	body := encodeCerts(ordered[:1])
	before, after, fp, err := inspectCertificate(body)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	return &Certificate{Name: strings.TrimSpace(req.Name), DomainsJSON: domains, CertPEM: body, IssuerPEM: encodeCerts(ordered[1:]), KeyPEM: private, NotBefore: &before, NotAfter: &after, LastIssuedAt: &now, Fingerprint: fp, KeyType: leaf.PublicKeyAlgorithm.String(), Status: StatusIssued, ChallengeType: "import", NginxDataSourceID: req.NginxID}, nil
}

func (s *Resource) Import(ctx context.Context, req *CertificateImportRequest) (response.Response[CertificateView], error) {
	var empty response.Response[CertificateView]
	scope, err := domain.Must(ctx)
	if err != nil {
		return empty, err
	}
	if req == nil {
		return empty, apperror.New(400, "缺少证书")
	}
	c, err := materialFromImport(req)
	if err != nil {
		return empty, err
	}
	c.TenantID = scope.TenantID
	if req.ID != 0 {
		unlock := s.locks.lock(req.ID)
		defer unlock()
		old, err := s.repo.GetCertificate(ctx, scope.TenantID, req.ID)
		if err != nil {
			return empty, err
		}
		if old.ChallengeType != "import" || old.DomainsJSON != c.DomainsJSON {
			return empty, apperror.New(400, "只允许替换域名一致的导入证书")
		}
		c.Record = old.Record
		c.Name = old.Name
		c.NginxDataSourceID = old.NginxDataSourceID
		if err = s.repo.SaveCertificate(ctx, c); err != nil {
			return empty, err
		}
	} else {
		if c.Name == "" || len([]rune(c.Name)) > 120 {
			return empty, apperror.New(400, "请填写证书名称（最多 120 字）")
		}
		if req.NginxID != 0 {
			source, e := s.sources.Get(ctx, scope.TenantID, req.NginxID)
			if e != nil {
				return empty, e
			}
			if source.Type != "nginx" || source.Status != "active" {
				return empty, apperror.New(400, "需要有效的 Nginx 数据源")
			}
		}
		if _, err = s.repo.createWithJob(ctx, c); err != nil {
			return empty, err
		}
	}
	v, err := s.detailCertificate(ctx, scope.TenantID, c.ID)
	if err != nil {
		return empty, err
	}
	return response.Success(v.CertificateView), nil
}

func (s *Resource) Versions(ctx context.Context, req *VersionRequest) (response.Response[[]Version], error) {
	var empty response.Response[[]Version]
	scope, err := domain.Must(ctx)
	if err != nil {
		return empty, err
	}
	if req == nil || req.ID == 0 {
		return empty, apperror.New(400, "缺少证书 ID")
	}
	if _, err = s.repo.GetCertificate(ctx, scope.TenantID, req.ID); err != nil {
		return empty, err
	}
	rows, err := s.repo.versions(ctx, scope.TenantID, req.ID)
	if err != nil {
		return empty, err
	}
	return response.Success(rows), nil
}

func (s *Resource) Rollback(ctx context.Context, req *VersionRequest) (response.Response[CertificateView], error) {
	var empty response.Response[CertificateView]
	scope, err := domain.Must(ctx)
	if err != nil {
		return empty, err
	}
	if req == nil || req.VersionID == 0 || req.ID == 0 {
		return empty, apperror.New(400, "缺少证书或版本 ID")
	}
	unlock := s.locks.lock(req.ID)
	defer unlock()
	c, err := s.repo.GetCertificate(ctx, scope.TenantID, req.ID)
	if err != nil {
		return empty, err
	}
	if running, e := s.tasks.HasRunning(ctx, scope.TenantID, c.ID); e != nil {
		return empty, e
	} else if running {
		return empty, apperror.New(409, "请等待任务完成")
	}
	v, err := s.repo.version(ctx, c, req.VersionID)
	if err != nil {
		return empty, err
	}
	if v.DomainsJSON != c.DomainsJSON || v.NotAfter == nil || !time.Now().Before(*v.NotAfter) {
		return empty, apperror.New(400, "证书已过期或域名不一致")
	}
	c.NotBefore, c.NotAfter, c.Fingerprint, c.KeyType = v.NotBefore, v.NotAfter, v.Fingerprint, v.KeyType
	c.CertPEM, c.KeyPEM, c.IssuerPEM = v.CertPEM, v.KeyPEM, v.IssuerPEM
	c.Status, c.LastDeployedAt, c.LastIssuedAt, c.LastError = StatusIssued, nil, &v.CreatedAt, ""
	if err = s.repo.SaveCertificate(ctx, c); err != nil {
		return empty, err
	}
	out, err := s.detailCertificate(ctx, c.TenantID, c.ID)
	if err != nil {
		return empty, err
	}
	return response.Success(out.CertificateView), nil
}
func (r *Repository) versions(ctx context.Context, tenant, id uint) ([]Version, error) {
	rows := []Version{}
	err := r.db.WithContext(ctx).Omit("key_pem", "cert_pem", "issuer_pem").Where("tenant_id=? AND certificate_id=?", tenant, id).Order("id desc").Find(&rows).Error
	return rows, err
}
func (r *Repository) version(ctx context.Context, c *Certificate, id uint) (Version, error) {
	var v Version
	err := r.db.WithContext(ctx).Where("tenant_id=? AND certificate_id=? AND id=?", c.TenantID, c.ID, id).First(&v).Error
	if err != nil {
		return v, database.MapError(err, "版本不存在")
	}
	return v, database.Unseal(r.db, c.TenantID, "version", &v.KeyPEM)
}
