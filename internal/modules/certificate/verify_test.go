package certificate

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sslplatform/internal/modules/datasource"
)

func TestTLSAndRollback(t *testing.T) {
	srv := httptest.NewTLSServer(nil)
	defer srv.Close()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	verify := func(ctx context.Context, host, body string) error {
		return verifyTLS(ctx, srv.Listener.Addr().String(), &tls.Config{RootCAs: pool, ServerName: host}, body)
	}
	expected := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
	if err := verify(t.Context(), "example.com", expected); err != nil {
		t.Fatal(err)
	}
	if err := verify(t.Context(), "wrong.example.org", expected); err == nil {
		t.Fatal("SNI 不匹配")
	}
	dir := t.TempDir()
	c, k, err := MintSelfSigned([]string{"example.com"})
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".pem", ".key"} {
		if err = os.WriteFile(filepath.Join(dir, "example.com"+ext), []byte("old"+ext), 0600); err != nil {
			t.Fatal(err)
		}
	}
	d := nginxDeployer{verify: verify}
	_, err = d.Deploy(t.Context(), DeployRequest{Domains: []string{"example.com"}, CertPEM: c, KeyPEM: k, Nginx: datasource.NginxConfig{CertDir: dir, NginxBin: writeNginx(t, dir, false), TestBefore: true, Action: "reload", VerifyHost: "example.com"}})
	if err == nil || !strings.Contains(err.Error(), "线上证书与目标证书不一致") {
		t.Fatalf("部署应失败 %v", err)
	}
	for _, ext := range []string{".pem", ".key"} {
		raw, e := os.ReadFile(filepath.Join(dir, "example.com"+ext))
		if e != nil || string(raw) != "old"+ext {
			t.Fatal("文件恢复失败", e)
		}
	}
}
