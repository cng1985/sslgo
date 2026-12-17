package notify

import (
	"context"
	"sslplatform/internal/platform/activity"
	"time"

	"gorm.io/gorm"

	"sslplatform/internal/platform/database"
	"sslplatform/internal/platform/errors"
)

type Repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) *Repository { return &Repository{db} }

func (r *Repository) list(ctx context.Context, tenant uint) ([]Channel, error) {
	rows := []Channel{}
	err := r.db.WithContext(ctx).Omit("ciphertext").Where("tenant_id = ?", tenant).Order("id DESC").Find(&rows).Error
	return rows, err
}

func (r *Repository) get(ctx context.Context, tenant, id uint) (Channel, error) {
	var row Channel
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND id = ?", tenant, id).First(&row).Error
	return row, database.MapError(err, "通知渠道不存在")
}

func (r *Repository) save(ctx context.Context, c *Channel) error {
	if c.ID == 0 {
		return database.MapError(r.db.WithContext(ctx).Create(c).Error, "渠道不存在")
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(c).Where("tenant_id = ? AND updated_at = ?", c.TenantID, c.UpdatedAt).
			Select("Name", "Enabled", "Target", "SMTPHost", "Port", "Username", "From", "To", "Signed", "Ciphertext", "UpdatedAt").Updates(c)
		if res.Error != nil {
			return database.MapError(res.Error, "渠道不存在")
		}
		if res.RowsAffected == 0 {
			return apperror.New(409, "渠道已变更，请刷新")
		}
		if !c.Enabled {
			return tx.Where("channel_id = ? AND tenant_id = ?", c.ID, c.TenantID).Delete(&Delivery{}).Error
		}
		return nil
	})
}

func (r *Repository) remove(ctx context.Context, tenant, id uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Where("tenant_id = ? AND id = ?", tenant, id).Delete(&Channel{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return apperror.New(404, "通知渠道不存在")
		}
		return tx.Where("channel_id = ? AND tenant_id = ?", id, tenant).Delete(&Delivery{}).Error
	})
}

func (r *Repository) record(ctx context.Context, c Channel, result string, e Event, success bool) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		log := activity.Entry{TenantID: c.TenantID, Kind: "delivery", Actor: c.Name, Action: e.Status, Target: e.Host, Detail: result, Success: success}
		if err := tx.Create(&log).Error; err != nil {
			return err
		}
		return tx.Model(&Channel{}).Where("tenant_id = ? AND id = ? AND updated_at = ?", c.TenantID, c.ID, c.UpdatedAt).UpdateColumns(map[string]any{"last_at": time.Now(), "last_result": result}).Error
	})
}

// Transition 与监控结果共用事务。状态更新后不再投递旧告警。
func Transition(tx *gorm.DB, tenant, id uint, previous string, e Event) error {
	if previous == e.Status {
		return nil
	}
	if err := tx.Where("tenant_id = ? AND monitor_id = ?", tenant, id).Delete(&Delivery{}).Error; err != nil {
		return err
	}
	switch e.Status {
	case "healthy":
		if previous != "warning" && previous != "expired" && previous != "error" {
			return nil
		}
	case "warning", "expired", "error":
	default:
		return nil
	}
	return Enqueue(tx, tenant, id, e)
}

func Enqueue(tx *gorm.DB, tenant, id uint, e Event) error {
	var ids []uint
	if err := tx.Model(&Channel{}).Where("tenant_id = ? AND enabled = ?", tenant, true).Pluck("id", &ids).Error; err != nil {
		return err
	}
	for _, channel := range ids {
		delivery := Delivery{TenantID: tenant, MonitorID: id, ChannelID: channel, Event: e, Due: time.Now()}
		if err := tx.Create(&delivery).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) claim(ctx context.Context) (Delivery, bool, error) {
	var job Delivery
	now := time.Now()
	res := r.db.WithContext(ctx).Where("due <= ?", now).Order("due, id").Limit(1).Find(&job)
	if res.Error != nil || res.RowsAffected == 0 {
		return job, false, res.Error
	}
	// 临时租约防止多个进程同时发送，进程中断后可重新领取。
	res = r.db.WithContext(ctx).Model(&job).Where("due <= ?", now).Update("due", now.Add(time.Minute))
	return job, res.RowsAffected == 1, res.Error
}

func (r *Repository) finish(ctx context.Context, job Delivery, retry bool) error {
	if !retry || job.Attempts >= 2 {
		return r.db.WithContext(ctx).Delete(&job).Error
	}
	delay := time.Minute
	if job.Attempts == 1 {
		delay = 5 * time.Minute
	}
	return r.db.WithContext(ctx).Model(&job).Updates(map[string]any{"attempts": job.Attempts + 1, "due": time.Now().Add(delay)}).Error
}
