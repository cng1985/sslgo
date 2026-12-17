package monitor

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"sslplatform/internal/modules/notify"
	"sslplatform/internal/platform/database"
	"sslplatform/internal/platform/domain"
	"sslplatform/internal/platform/errors"
	"sslplatform/internal/platform/response"
)

type Repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) *Repository { return &Repository{db} }

func (r *Repository) list(ctx context.Context, tenant uint, in Search) (response.PageResponse[Monitor], error) {
	page, size := domain.Norm(in.Page, in.Size)
	q := r.db.WithContext(ctx).Model(&Monitor{}).Where("tenant_id = ?", tenant)
	if kw := strings.TrimSpace(in.Keyword); kw != "" {
		q = q.Where("host LIKE ?", "%"+kw+"%")
	}
	if in.Status != "" {
		q = q.Where("status = ?", in.Status)
	}
	var total int64
	var rows []Monitor
	if err := q.Count(&total).Error; err != nil {
		return response.PageResponse[Monitor]{}, err
	}
	err := q.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return response.PageOf(rows, page, size, total), err
}

func (r *Repository) get(ctx context.Context, tenant, id uint) (Monitor, error) {
	var row Monitor
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND id = ?", tenant, id).First(&row).Error
	return row, database.MapError(err, "监控不存在")
}

func (r *Repository) create(ctx context.Context, row *Monitor) error {
	return database.MapError(r.db.WithContext(ctx).Create(row).Error, "监控不存在")
}

// 握手期间发生修改、暂停或删除时，丢弃过期的检查结果。
func (r *Repository) update(ctx context.Context, row *Monitor, previous string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {

		rev := row.Revision
		row.Revision++
		res := tx.Model(row).Where("tenant_id = ? AND revision = ?", row.TenantID, rev).
			Select("Host", "WarnDays", "IntervalMinutes", "Enabled", "Status", "Message", "Issuer", "NotAfter", "NextCheck", "CheckedAt", "Revision").Updates(row)
		if res.Error != nil {
			return database.MapError(res.Error, "监控不存在")
		}
		if res.RowsAffected == 0 {
			return apperror.New(409, "监控已变更，请刷新")
		}
		event := notify.Event{Host: row.Host, Status: row.Status, NotAfter: row.NotAfter, Message: row.Message}
		if row.CheckedAt != nil {
			event.CheckedAt = *row.CheckedAt
		}
		return notify.Transition(tx, row.TenantID, row.ID, previous, event)
	})
}

func (r *Repository) remove(ctx context.Context, tenant, id uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Where("tenant_id = ? AND id = ?", tenant, id).Delete(&Monitor{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return apperror.New(404, "监控不存在")
		}
		return notify.Transition(tx, tenant, id, "deleted", notify.Event{})
	})
}

func (r *Repository) due(ctx context.Context) ([]Monitor, error) {
	var rows []Monitor
	err := r.db.WithContext(ctx).Where("enabled = ? AND next_check <= ?", true, time.Now()).Order("next_check, id").Limit(20).Find(&rows).Error
	return rows, err
}
