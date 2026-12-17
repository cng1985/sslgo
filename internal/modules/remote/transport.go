package remote

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"time"

	"golang.org/x/crypto/ssh"
	"sslplatform/internal/modules/certificate"
	"sslplatform/internal/modules/datasource"
	"sslplatform/internal/platform/netguard"
)

type bundle struct{ Site, Cert, Key, Issuer string }

func (b bundle) validate() error {
	pair, err := tls.X509KeyPair([]byte(b.Cert), []byte(b.Key))
	if err != nil || !netguard.ValidHost(b.Site) {
		return errors.New("证书、私钥或站点无效")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || leaf.VerifyHostname(b.Site) != nil || time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) {
		return errors.New("证书、私钥、有效期或部署域名不匹配")
	}
	return nil
}

// Receive 仅允许目标机预设的站点和目录，拒绝客户端传入命令或路径。
func Receive(in io.Reader, host, dir string) error {
	var b bundle
	raw, err := io.ReadAll(io.LimitReader(in, 4<<20+1))
	if err != nil || len(raw) > 4<<20 || json.Unmarshal(raw, &b) != nil || host != b.Site {
		return errors.New("部署请求与目标站点不匹配")
	}
	if err = b.validate(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	_, err = certificate.NewDeployer().Deploy(ctx, certificate.DeployRequest{
		Domains: []string{host}, CertPEM: b.Cert, KeyPEM: b.Key, IssuerPEM: b.Issuer,
		Nginx: datasource.NginxConfig{CertDir: dir, NginxBin: "nginx", Action: datasource.ActionReload, TestBefore: true, VerifyHost: host}})
	return err
}

func connect(ctx context.Context, s Server, key ssh.Signer, b *bundle) error {
	addr, err := netip.ParseAddr(s.Host)
	if err != nil || !netguard.PublicIP(addr) {
		return errors.New("需要公网 IP")
	}
	target := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	conn, err := (&net.Dialer{Timeout: 6 * time.Second}).DialContext(ctx, "tcp", target)
	if err != nil {
		return err
	}
	return exchange(ctx, conn, s, key, b)
}

const Receipt = "sslgo-nginx-verified-v1"
const command = "/usr/local/bin/sslplatform receive-nginx"

func exchange(ctx context.Context, conn net.Conn, s Server, key ssh.Signer, b *bundle) error {
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := conn.SetDeadline(time.Now().Add(45 * time.Second)); err != nil {
		return err
	}
	cc, ch, req, err := ssh.NewClientConn(conn, conn.RemoteAddr().String(), &ssh.ClientConfig{
		User: s.User, Auth: []ssh.AuthMethod{ssh.PublicKeys(key)},
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			if ssh.FingerprintSHA256(k) != s.Fingerprint {
				return errors.New("SSH 主机指纹不匹配")
			}
			return nil
		}})
	if err != nil {
		return err
	}
	client := ssh.NewClient(cc, ch, req)
	defer client.Close()
	if b == nil {
		return nil
	}
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	session.Stdin = bytes.NewReader(raw)
	out, err := session.StdoutPipe()
	if err != nil {
		return err
	}
	if err = session.Start(command); err != nil {
		return err
	}
	reply, err := io.ReadAll(io.LimitReader(out, int64(len(Receipt)+2)))
	if err != nil || string(reply) != Receipt+"\n" {
		return errors.New("目标机未确认 TLS 验证结果")
	}
	return session.Wait()
}
