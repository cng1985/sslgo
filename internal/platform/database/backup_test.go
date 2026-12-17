package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestSnapshotRotationAndRestore(t *testing.T) {
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "live.db")))
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := db.DB()
	defer conn.Close()
	if err = AutoMigrate(db, nil); err != nil {
		t.Fatal(err)
	}
	if err = MarkSchema(db, "0004"); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 4, 0, 0, 0, time.UTC)
	for i := 0; i < 9; i++ {
		if err = snapshot(t.Context(), db, dir, start.AddDate(0, 0, i)); err != nil {
			t.Fatal(err)
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "sslgo-*.db"))
	if len(files) != 7 || filepath.Base(files[0]) != "sslgo-2026-01-03.db" {
		t.Fatal(files)
	}
	if err = MarkSchema(db, "0005"); err != nil {
		t.Fatal(err)
	}
	if err = snapshot(t.Context(), db, dir, start.AddDate(0, 0, 8)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "restored.db")
	if err = Restore(files[6], path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("权限不正确")
	}
	if err = Restore(files[6], path); err == nil {
		t.Fatal("不应覆盖现有库")
	}
	restored, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	var n int
	if err = restored.QueryRow("SELECT count(*) FROM schema_migrations").Scan(&n); err != nil || n != 1 {
		t.Fatal("未保留当日首份快照", err)
	}
	bad := filepath.Join(dir, "bad.db")
	os.WriteFile(bad, []byte("broken"), 0600)
	if Restore(bad, path+"2") == nil {
		t.Fatal("损坏的数据库未被拒绝")
	}
	if InstallKey(db, path+".material-key") == nil {
		t.Fatal("不应生成新密钥")
	}
}

func TestLegacyEncryption(t *testing.T) {
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "test.db")))
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := db.DB()
	defer conn.Close()
	if err = InstallKey(db, filepath.Join(dir, "key")); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"CREATE TABLE certificates (id integer,tenant_id integer,key_pem text)", "CREATE TABLE datasources (id integer,tenant_id integer,config_json text)", "INSERT INTO certificates VALUES(1,3,'testkey')", "INSERT INTO datasources VALUES(1,3,'testconfig')"} {
		if err = db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err = EncryptLegacy(db); err != nil {
			t.Fatal(err)
		}
	}
	var s string
	if err = db.Raw("SELECT key_pem FROM certificates").Row().Scan(&s); err != nil || !strings.HasPrefix(s, prefix) {
		t.Fatal(err)
	}
	if Unseal(db, 4, "certificate", &s) == nil || Unseal(db, 3, "datasource", &s) == nil {
		t.Fatal("错误租户或用途")
	}
	if err = Unseal(db, 3, "certificate", &s); err != nil || s != "testkey" {
		t.Fatal("解密失败", err)
	}
}
