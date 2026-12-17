package notify

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"path/filepath"
	"sslplatform/internal/platform/activity"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"sslplatform/internal/platform/config"
	"sslplatform/internal/platform/domain"
	"sslplatform/internal/platform/errors"
)

func TestQueue(t *testing.T) {
	cfg := new(config.Config)
	cfg.Database.Path = filepath.Join(t.TempDir(), "test.db")
	db, err := gorm.Open(sqlite.Open(cfg.Database.Path))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	if err := db.AutoMigrate(&Channel{}, &Delivery{}, &activity.Entry{}); err != nil {
		t.Fatal(err)
	}
	s := NewResource(NewRepository(db), cfg)
	ctx := domain.With(t.Context(), domain.Scope{TenantID: 1, UserID: 1})
	other := domain.With(t.Context(), domain.Scope{TenantID: 2, UserID: 2})
	req := Request{Kind: "custom", Name: "ops", URL: "https://notify.example.com/secret-hook", Enabled: true}
	created, err := s.Save(ctx, &req)
	if err != nil {
		t.Fatal(err)
	}
	req.ID = created.Data.ID
	if bytes.Contains(created.Data.Ciphertext, []byte("secret-hook")) {
		t.Fatal("plaintext in database")
	}
	raw, _ := json.Marshal(created)
	if bytes.Contains(raw, []byte("secret-hook")) {
		t.Fatal("URL returned")
	}
	if _, err = s.Delete(other, &req); !apperror.IsCode(err, 404) {
		t.Fatal(err)
	}
	if _, err = s.Test(other, &req); !apperror.IsCode(err, 404) {
		t.Fatal(err)
	}
	req.Name = "ops2"
	req.URL = ""
	if _, err = s.Save(ctx, &req); err != nil {
		t.Fatal(err)
	}
	calls := 0
	s.deliver = func(_ context.Context, c Channel, cred credentials, e Event) error {
		calls++
		if cred.URL != "https://notify.example.com/secret-hook" || c.Name != "ops2" {
			t.Fatal("credentials lost")
		}
		if calls == 1 {
			return errors.New("temporary")
		}
		return nil
	}
	transition := func(from, to string) {
		t.Helper()
		if err := Transition(db, 1, 7, from, Event{Host: "example.com", Status: to, CheckedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	process := func(want bool) {
		t.Helper()
		if ok, err := s.process(ctx); ok != want || err != nil {
			t.Fatalf("process %v %v", ok, err)
		}
	}
	transition("pending", "healthy")
	process(false)
	transition("healthy", "warning")
	process(true)
	var retry Delivery
	if err := db.First(&retry).Error; err != nil || retry.Attempts != 1 || !retry.Due.After(time.Now()) {
		t.Fatal(err, retry)
	}
	if err := db.Model(&retry).Update("due", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	process(true)
	transition("warning", "warning")
	process(false)
	transition("warning", "healthy")
	process(true)
	transition("healthy", "error")
	req.Enabled = false
	if _, err := s.Save(ctx, &req); err != nil {
		t.Fatal(err)
	}
	process(false)
	transition("error", "expired")
	process(false)
	if calls != 3 {
		t.Fatal(calls)
	}
	if _, err = s.Test(ctx, &req); err != nil || calls != 4 {
		t.Fatal(err, calls)
	}
	var entries []activity.Entry
	if err := db.Where("tenant_id=? AND kind=?", 1, "delivery").Order("id").Find(&entries).Error; err != nil || len(entries) != 4 || entries[0].Success || !entries[3].Success {
		t.Fatalf("发送审计 %v %v", entries, err)
	}
	list, err := s.List(ctx, nil)
	if err != nil || len(list.Data) != 1 || list.Data[0].LastResult != "测试：已发送" {
		t.Fatal(err, list)
	}
}

type mockHTTP func(*http.Request) (*http.Response, error)

func (m mockHTTP) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }

func TestWebhooks(t *testing.T) {
	for kind, target := range map[string]string{
		"wecom":    "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=demo",
		"dingtalk": "https://oapi.dingtalk.com/robot/send?access_token=demo",
		"custom":   "https://notify.example.com/events",
	} {
		t.Run(kind, func(t *testing.T) {
			resp := `{"errcode":0}`
			client := &http.Client{Transport: mockHTTP(func(req *http.Request) (*http.Response, error) {
				if req.Method != "POST" {
					t.Fatal(req.Method)
				}
				b, _ := io.ReadAll(req.Body)
				if kind == "custom" {
					var event Event
					if json.Unmarshal(b, &event) != nil || event.Status != "warning" || event.Host != "example.com" {
						t.Fatal(string(b))
					}
				} else {
					var robot struct {
						Msgtype string
						Text    struct{ Content string }
					}
					if json.Unmarshal(b, &robot) != nil || robot.Msgtype != "text" || !strings.Contains(robot.Text.Content, "即将到期") {
						t.Fatal(string(b))
					}
				}
				if kind == "dingtalk" {
					q := req.URL.Query()
					if q.Get("timestamp") == "" || q.Get("sign") != signDing(q.Get("timestamp"), "demo") || q.Get("access_token") != "demo" {
						t.Fatal("signature missing")
					}
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(resp))}, nil
			})}
			post := func() error {
				return webhook(t.Context(), client, Channel{Kind: kind}, credentials{URL: target, Secret: "demo"}, Event{Host: "example.com", Status: "warning", CheckedAt: time.Now()})
			}
			if err := post(); err != nil {
				t.Fatal(err)
			}
			resp = `{"errcode":4001,"errmsg":"secret"}`
			if kind != "custom" {
				if err := post(); err == nil || strings.Contains(err.Error(), "secret") {
					t.Fatal(err)
				}
			}
		})
	}
	for _, raw := range []string{"http://example.com", "https://localhost", "https://127.0.0.1", "https://user@example.com", "https://example.com:8443"} {
		if _, err := validateURL("custom", raw); err == nil {
			t.Fatal(raw)
		}
	}
}

func TestEmail(t *testing.T) {
	fixture := httptest.NewTLSServer(nil)
	defer fixture.Close()
	roots := x509.NewCertPool()
	roots.AddCert(fixture.Certificate())
	for _, port := range []int{465, 587} {
		t.Run(fmt.Sprint(port), func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			ch := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					ch <- err
					return
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(5 * time.Second))
				ch <- serveSMTP(conn, fixture.TLS, port)
			}()
			raw, err := net.Dial("tcp", listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			c := Channel{SMTPHost: "example.com", Port: port, Username: "test", From: "sender@example.com", To: "ops@example.com"}
			e := Event{Status: "test", CheckedAt: time.Now()}
			err = email(t.Context(), raw, &tls.Config{RootCAs: roots, ServerName: "example.com"}, c, "test", e)
			if serverErr := <-ch; serverErr != nil || err != nil {
				t.Fatal(serverErr, err)
			}
		})
	}
}

func serveSMTP(conn net.Conn, config *tls.Config, port int) error {
	if port == 465 {
		conn = tls.Server(conn, config)
	}
	rd := textproto.NewReader(bufio.NewReader(conn))
	fmt.Fprint(conn, "220 example.com ready\r\n")
	for {
		line, err := rd.ReadLine()
		if err != nil {
			return err
		}
		switch strings.Fields(line)[0] {
		case "EHLO":
			fmt.Fprint(conn, "250-example.com\r\n250-STARTTLS\r\n250 AUTH PLAIN\r\n")
		case "STARTTLS":
			fmt.Fprint(conn, "220 ready\r\n")
			conn = tls.Server(conn, config)
			rd = textproto.NewReader(bufio.NewReader(conn))
		case "AUTH":
			if _, ok := conn.(*tls.Conn); !ok {
				return errors.New("insecure auth")
			}
			fmt.Fprint(conn, "235 OK\r\n")
		case "MAIL", "RCPT":
			fmt.Fprint(conn, "250 OK\r\n")
		case "DATA":
			fmt.Fprint(conn, "354 data\r\n")
			data, err := rd.ReadDotBytes()
			if err != nil {
				return err
			}
			_, payload, ok := strings.Cut(string(data), "\n\n")
			decoded, err := base64.StdEncoding.DecodeString(payload)
			if !ok || err != nil || !strings.Contains(string(decoded), "测试通知") {
				return errors.New("invalid MIME body")
			}
			fmt.Fprint(conn, "250 OK\r\n")
		case "QUIT":
			fmt.Fprint(conn, "221 bye\r\n")
			return nil
		default:
			return errors.New("unexpected SMTP command")
		}
	}
}
