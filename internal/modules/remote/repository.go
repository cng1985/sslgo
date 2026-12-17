package remote

import (
	"context"
	"time"

	"gorm.io/gorm"
	"sslplatform/internal/modules/notify"
	"sslplatform/internal/platform/database"
	"sslplatform/internal/platform/domain"
	"sslplatform/internal/platform/errors"
)

type Server struct {
	domain.Record
	TenantID    uint   `json:"-" gorm:"index"`
	Name        string `json:"name"`
	Host        string `json:"host"`
	User        string `json:"user"`
	Port        int    `json:"port"`
	Site        string `json:"site"`
	Fingerprint string `json:"fingerprint"`
	PrivateKey  string `json:"-"`
	LastResult  string `json:"lastResult"`
}

func (Server) TableName() string { return "remote_servers" }

type Repository struct{ db *gorm.DB }

func (r Repository) get(ctx context.Context, tenant, id uint) (Server, error) {
	var s Server
	err := r.db.WithContext(ctx).Where("tenant_id=? AND id=?", tenant, id).First(&s).Error
	return s, database.MapError(err, "服务器不存在")
}
func (r Repository) list(ctx context.Context, tenant uint) ([]Server, error) {
	out := []Server{}
	err := r.db.WithContext(ctx).Omit("private_key").Where("tenant_id=?", tenant).Order("id DESC").Find(&out).Error
	return out, err
}
func (r Repository) save(ctx context.Context, s *Server) error {
	db := r.db.WithContext(ctx)
	if s.ID == 0 {
		return db.Create(s).Error
	}
	return changed(db.Model(s).Where("tenant_id=? AND updated_at=?", s.TenantID, s.UpdatedAt).Select("Name", "Host", "User", "Port", "Site", "Fingerprint", "PrivateKey", "LastResult", "UpdatedAt").Updates(s))
}
func changed(q *gorm.DB) error {
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected == 0 {
		return apperror.New(409, "服务器已变更，请刷新")
	}
	return nil
}
func (r Repository) remove(ctx context.Context, s Server) error {
	return changed(r.db.WithContext(ctx).Where("tenant_id=? AND updated_at=?", s.TenantID, s.UpdatedAt).Delete(&s))
}
func (r Repository) record(s Server, result string, failed bool) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if failed {
			if err := notify.Enqueue(tx, s.TenantID, 0, notify.Event{Host: s.Site, Status: "deploy_failed", Message: result, CheckedAt: time.Now()}); err != nil {
				return err
			}
		}
		return changed(tx.Model(&s).Where("tenant_id=? AND updated_at=?", s.TenantID, s.UpdatedAt).Update("last_result", result))
	})
}
