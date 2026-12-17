package database

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"time"

	"go.uber.org/fx"
	"gorm.io/gorm"
	"sslplatform/internal/platform/config"
)

func checkSnapshot(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	u := url.URL{Scheme: "file", Path: abs, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err = db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("备份完整性检查失败")
	}
	var count int
	if err = db.QueryRow("SELECT count(*) FROM schema_migrations").Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("缺少版本记录")
	}
	return nil
}

// Restore 始终还原至新文件，保留现有数据库和密钥。
func Restore(src, dst string) error {
	if err := checkSnapshot(src); err != nil {
		return err
	}
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(dst + suffix); !os.IsNotExist(err) {
			return fmt.Errorf("目标文件已存在或不可用")
		}
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	f.Close()
	abs, _ := filepath.Abs(src)
	u := url.URL{Scheme: "file", Path: abs, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", u.String())
	if err == nil {
		defer db.Close()
		_, err = db.Exec("VACUUM INTO ?", dst)
	}
	if err == nil {
		err = checkSnapshot(dst)
	}
	if err != nil {
		os.Remove(dst)
	}
	return err
}

func snapshot(ctx context.Context, db *gorm.DB, dir string, now time.Time) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return err
	}
	name := filepath.Join(dir, "sslgo-"+now.Format("2006-01-02")+".db")
	if _, err := os.Stat(name); os.IsNotExist(err) {
		tmp, err := os.CreateTemp(dir, ".pending-")
		if err != nil {
			return err
		}
		tmp.Close()
		defer os.Remove(tmp.Name())
		if err = db.WithContext(ctx).Exec("VACUUM INTO ?", tmp.Name()).Error; err != nil {
			return err
		}
		if err = checkSnapshot(tmp.Name()); err != nil {
			return err
		}
		if err = os.Rename(tmp.Name(), name); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var dates []string
	for _, file := range files {
		if _, err := time.Parse("sslgo-2006-01-02.db", file.Name()); err == nil && file.Type().IsRegular() {
			dates = append(dates, file.Name())
		}
	}
	sort.Strings(dates)
	for len(dates) > 7 {
		if err := os.Remove(filepath.Join(dir, dates[0])); err != nil {
			return err
		}
		dates = dates[1:]
	}
	return nil
}

func StartBackups(lc fx.Lifecycle, db *gorm.DB, cfg *config.Config, _ Ready) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	lc.Append(fx.Hook{OnStart: func(context.Context) error {
		go func() {
			defer close(done)
			ticker := time.NewTicker(time.Hour)
			defer ticker.Stop()
			for {
				if err := snapshot(ctx, db, cfg.Database.Path+".backups", time.Now()); err != nil && ctx.Err() == nil {
					slog.Error("数据库备份失败", "err", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
		return nil
	}, OnStop: func(ctx context.Context) error {
		cancel()
		select {
		case <-done:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}})
}
