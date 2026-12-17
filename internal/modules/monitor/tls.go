package monitor

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"sslplatform/internal/platform/netguard"
	"time"
)

// 连接已校验的 IP，避免再次解析域名。SNI 和证书校验仍使用原始域名。
func inspect(ctx context.Context, settings Settings) Result {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if !netguard.ValidHost(settings.Host) {
		return Result{Status: "error", Message: "域名无效"}
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", settings.Host+".")
	if err != nil || len(ips) == 0 {
		return Result{Status: "error", Message: "域名解析失败"}
	}
	for _, ip := range ips {
		if !netguard.PublicIP(ip) {
			return Result{Status: "error", Message: "仅支持公网地址"}
		}
	}
	addresses := make([]string, 0, len(ips))
	for _, ip := range ips {
		addresses = append(addresses, net.JoinHostPort(ip.String(), "443"))
	}
	return verifyTLS(ctx, settings, addresses, nil)
}

func verifyTLS(ctx context.Context, settings Settings, addresses []string, roots *x509.CertPool) Result {
	dialer := tls.Dialer{Config: &tls.Config{ServerName: settings.Host, MinVersion: tls.VersionTLS12, RootCAs: roots}}
	for _, addr := range addresses {
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		if err != nil {
			var verify *tls.CertificateVerificationError
			if errors.As(err, &verify) {
				var invalid x509.CertificateInvalidError
				if errors.As(err, &invalid) && invalid.Reason == x509.Expired && len(verify.UnverifiedCertificates) > 0 {
					leaf := verify.UnverifiedCertificates[0]
					if !time.Now().Before(leaf.NotAfter) {
						return classify(leaf, settings.WarnDays, time.Now())
					}
				}
				return Result{Status: "error", Message: "证书不受信任、域名不匹配或尚未生效"}
			}
			if ctx.Err() != nil {
				break
			}
			continue
		}
		leaf := conn.(*tls.Conn).ConnectionState().PeerCertificates[0]
		conn.Close()
		return classify(leaf, settings.WarnDays, time.Now())
	}
	return Result{Status: "error", Message: "HTTPS 连接或 TLS 握手失败"}
}

func classify(cert *x509.Certificate, days int, now time.Time) Result {
	r := Result{Issuer: cert.Issuer.CommonName, NotAfter: &cert.NotAfter, Status: "healthy"}
	if !now.Before(cert.NotAfter) {
		r.Status = "expired"
	} else if !cert.NotAfter.After(now.Add(time.Duration(days) * 24 * time.Hour)) {
		r.Status = "warning"
	}
	return r
}
