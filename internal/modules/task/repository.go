package task

import (
	"context"
	"fmt"
	"sslplatform/internal/modules/notify"
	"sslplatform/internal/platform/database"
	"time"

	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, item *Task) error {
	return database.MapError(r.db.WithContext(ctx).Create(item).Error, "任务不存在")
}

func (r *Repository) Save(ctx context.Context, item *Task) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if item.Status == StatusFailed && item.Trigger == TriggerSchedule && item.Attempt < 2 && (item.Stage == "extract" || item.Stage == "transform") {
			next := time.Now().Add([]time.Duration{5 * time.Minute, 30 * time.Minute}[item.Attempt])
			item.RetryAt = &next
		}
		if err := tx.Save(item).Error; err != nil {
			return err
		}
		if item.Status != StatusFailed {
			return nil
		}
		event := "issue_failed"
		if item.Trigger == TriggerSchedule {
			event = "renew_failed"
		}
		if item.Stage == "load" || item.Stage == "verify" {
			event = "deploy_failed"
		}
		var name string
		if err := tx.Table("certificates").Where("tenant_id=? AND id=?", item.TenantID, item.CertificateID).Pluck("name", &name).Error; err != nil {
			return err
		}
		return notify.Enqueue(tx, item.TenantID, 0, notify.Event{Status: event, Host: name, Message: fmt.Sprintf("任务 #%d 在 %s 阶段失败，请查看任务记录", item.ID, item.Stage), CheckedAt: time.Now()})
	})
}

func (r *Repository) Get(ctx context.Context, tenantID, id uint) (*Task, error) {
	var item Task
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND id = ?", tenantID, id).First(&item).Error
	if err != nil {
		return nil, database.MapError(err, "任务不存在")
	}
	return &item, nil
}

func (r *Repository) GetByID(ctx context.Context, id uint) (*Task, error) {
	var item Task
	err := r.db.WithContext(ctx).First(&item, id).Error
	if err != nil {
		return nil, database.MapError(err, "任务不存在")
	}
	return &item, nil
}

func (r *Repository) List(ctx context.Context, tenantID uint, page, size int, filter ListFilter) ([]Task, int64, error) {
	q := r.db.WithContext(ctx).Model(&Task{}).Where("tenant_id = ?", tenantID)
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	if filter.CertificateID > 0 {
		q = q.Where("certificate_id = ?", filter.CertificateID)
	}
	if filter.ETLJobID > 0 {
		q = q.Where("etl_job_id = ?", filter.ETLJobID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Task
	err := q.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return rows, total, err
}

func (r *Repository) HasRunning(ctx context.Context, tenantID, certificateID uint) (bool, error) {
	var n int64
	cutoff := time.Now().Add(-15 * time.Minute)
	err := r.db.WithContext(ctx).Model(&Task{}).
		Where("tenant_id = ? AND certificate_id = ? AND status IN ? AND created_at >= ?", tenantID, certificateID, []string{StatusPending, StatusRunning}, cutoff).
		Count(&n).Error
	return n > 0, err
}

func (r *Repository) MarkRunning(ctx context.Context, id uint, stage string) error {
	now := time.Now()
	return r.db.WithContext(ctx).Model(&Task{}).Where("id = ?", id).Updates(map[string]any{
		"status":     StatusRunning,
		"stage":      stage,
		"started_at": now,
	}).Error
}

func (r *Repository) CountSince(ctx context.Context, tenantID uint, status string, since time.Time) (int64, error) {
	q := r.db.WithContext(ctx).Model(&Task{}).Where("tenant_id = ?", tenantID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if !since.IsZero() {
		q = q.Where("created_at >= ?", since)
	}
	var n int64
	err := q.Count(&n).Error
	return n, err
}

// 单进程 SQLite 服务重新启动后，失去执行者的任务不再阻塞同一证书。
func RecoverInterrupted(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var tasks []Task
		if err := tx.Where("status IN ?", []string{StatusRunning, StatusPending}).Find(&tasks).Error; err != nil {
			return err
		}
		for _, t := range tasks {
			now := time.Now()
			t.Status = StatusFailed
			t.Error = "服务中断，请核对签发和部署结果"
			t.FinishedAt = &now
			if err := NewRepository(tx).Save(context.Background(), &t); err != nil {
				return err
			}
		}
		if err := tx.Exec("UPDATE certificates SET status='failed',last_error='服务中断，请核对签发结果' WHERE status='issuing'").Error; err != nil {
			return err
		}
		return tx.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_active_task ON tasks(tenant_id,certificate_id) WHERE status IN ('pending','running')").Error
	})
}
