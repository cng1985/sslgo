package certificate

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/pem"
	"errors"
	"time"
)

func verifyTLS(ctx context.Context, addr string, cfg *tls.Config, body string) error {
	block, _ := pem.Decode([]byte(body))
	if block == nil {
		return errors.New("目标证书无效")
	}
	d := tls.Dialer{Config: cfg}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	if !bytes.Equal(conn.(*tls.Conn).ConnectionState().PeerCertificates[0].Raw, block.Bytes) {
		return errors.New("线上证书与目标证书不一致")
	}
	return nil
}

func verifyReload(ctx context.Context, host, body string) error {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	cfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	for {
		err := verifyTLS(ctx, "127.0.0.1:443", cfg, body)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(400 * time.Millisecond):
		}
	}
}
