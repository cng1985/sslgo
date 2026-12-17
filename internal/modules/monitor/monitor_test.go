package monitor

import (
	"context"
	"crypto/x509"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"sslplatform/internal/modules/notify"
	"sslplatform/internal/platform/domain"
	"sslplatform/internal/platform/errors"
	"sslplatform/internal/platform/netguard"
)

func TestAddressPolicy(t *testing.T) {
	for _, v := range []string{"127.0.0.1", "localhost", "*.example.com", "foo.local", "a.localhost", "https://example.com", "example.com:80", "user@example.com", "example.com/path", "a..com"} {
		if netguard.ValidHost(v) {
			t.Error("invalid host accepted", v)
		}
	}
	for _, v := range []string{"127.0.0.1", "::1", "::ffff:10.1.2.3", "169.254.169.254", "100.64.1.1", "192.168.0.2", "172.16.1.1", "fc00::1", "fe80::1", "64:ff9b::a00:1", "2002::1", "0.0.0.0"} {
		if netguard.PublicIP(netip.MustParseAddr(v)) {
			t.Error("non-public address accepted", v)
		}
	}
	if !netguard.ValidHost("example.com") || !netguard.PublicIP(netip.MustParseAddr("1.1.1.1")) {
		t.Fatal("valid input rejected")
	}
}

func TestTLSVerification(t *testing.T) {
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	cfg := Settings{Host: "example.com", WarnDays: 1}
	addresses := []string{server.Listener.Addr().String()}
	r := verifyTLS(t.Context(), cfg, addresses, roots)
	if r.Status != "healthy" || !r.NotAfter.Equal(server.Certificate().NotAfter) {
		t.Fatal(r)
	}
	cfg.Host = "wrong.invalid"
	if got := verifyTLS(t.Context(), cfg, addresses, roots); got.Status != "error" {
		t.Fatal(got)
	}
	now := time.Now()
	for d, want := range map[int]string{-1: "expired", 0: "expired", 10: "warning", 30: "warning", 31: "healthy"} {
		if r := classify(&x509.Certificate{NotAfter: now.Add(time.Duration(d) * 24 * time.Hour)}, 30, now); r.Status != want {
			t.Error(d, r)
		}
	}
}

func TestScheduledMonitor(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "monitor.db")))
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&Monitor{}, &notify.Channel{}, &notify.Delivery{}); err != nil {
		t.Fatal(err)
	}
	conn, _ := db.DB()
	defer conn.Close()
	if err := db.Create(&notify.Channel{TenantID: 2, Name: "test", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	svc := NewResource(NewRepository(db))
	ctx := domain.With(t.Context(), domain.Scope{TenantID: 2, UserID: 3})
	req := Request{Settings: Settings{Host: "test.example.com", Enabled: true, WarnDays: 10, IntervalMinutes: 5}}
	created, err := svc.Save(ctx, &req)
	if err != nil {
		t.Fatal(err)
	}
	req.ID = created.Data.ID
	calls := 0
	svc.probe = func(context.Context, Settings) Result {
		calls++
		return classify(&x509.Certificate{NotAfter: time.Now().Add(time.Hour)}, 10, time.Now())
	}
	svc.sweep(ctx)
	svc.sweep(ctx)
	row, err := svc.repo.get(ctx, 2, req.ID)
	if err != nil || row.Status != "warning" || row.CheckedAt == nil || row.NextCheck == nil || calls != 1 {
		t.Fatal(row, err, calls)
	}
	if _, err := svc.Check(ctx, &req); err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
	var queued []notify.Delivery
	if err := db.Find(&queued).Error; err != nil || len(queued) != 1 || queued[0].Status != "warning" || queued[0].MonitorID != req.ID {
		t.Fatal("连续检查应只产生一条告警", err, queued)
	}
	req.Enabled = false
	if _, err := svc.Save(ctx, &req); err != nil {
		t.Fatal(err)
	}
	if err := db.Find(&queued).Error; err != nil || len(queued) != 0 {
		t.Fatal("暂停后应取消待发消息", err, queued)
	}
	if err := svc.repo.update(ctx, &row, "warning"); !apperror.IsCode(err, 409) {
		t.Fatal("stale result accepted", err)
	}
	row, err = svc.repo.get(ctx, 2, req.ID)
	if err != nil || row.Status != "disabled" || row.Enabled || row.NextCheck != nil || row.NotAfter != nil {
		t.Fatal(row, err)
	}
}
