package remote

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"sslplatform/internal/modules/certificate"
)

func testSigner(t *testing.T) ssh.Signer {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func TestPinnedSSH(t *testing.T) {
	host, client := testSigner(t), testSigner(t)
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if meta.User() != "deployer" || !bytes.Equal(key.Marshal(), client.PublicKey().Marshal()) {
			return nil, fmt.Errorf("bad user")
		}
		return nil, nil
	}}
	cfg.AddHostKey(host)
	site := "site.example.com"
	cert, key, err := certificate.MintSelfSigned([]string{site})
	if err != nil {
		t.Fatal(err)
	}
	data := bundle{Site: site, Cert: cert, Key: key}
	if err = data.validate(); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(data)
	if Receive(bytes.NewReader(raw), "other.example.com", t.TempDir()) == nil {
		t.Fatal("站点不符")
	}
	for _, mode := range []string{"ok", "wrong-key", "no-receipt", "test"} {
		t.Run(mode, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			done := make(chan struct{})
			go func() {
				defer close(done)
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(4 * time.Second))
				server, channels, requests, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					return
				}
				defer server.Close()
				go ssh.DiscardRequests(requests)
				ch, ok := <-channels
				if !ok {
					return
				}
				session, reqs, err := ch.Accept()
				if err != nil {
					return
				}
				defer session.Close()
				req := <-reqs
				var cmd struct{ Command string }
				if req == nil || req.Type != "exec" || ssh.Unmarshal(req.Payload, &cmd) != nil || cmd.Command != command {
					return
				}
				req.Reply(true, nil)
				received, err := io.ReadAll(session)
				if err != nil || !bytes.Equal(raw, received) {
					t.Error("证书传输不一致")
					return
				}
				if mode == "ok" {
					fmt.Fprintln(session, Receipt)
				}
				session.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
			}()
			conn, err := net.Dial("tcp", ln.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			row := Server{User: "deployer", Fingerprint: ssh.FingerprintSHA256(host.PublicKey())}
			if mode == "wrong-key" {
				row.Fingerprint = ssh.FingerprintSHA256(client.PublicKey())
			}
			send := &data
			if mode == "test" {
				send = nil
			}
			err = exchange(t.Context(), conn, row, client, send)
			<-done
			if (err == nil) != (mode == "ok" || mode == "test") {
				t.Fatalf("unexpected SSH result %v", err)
			}
		})
	}
}
