package certificate

import (
	"context"
	"sslplatform/internal/modules/task"
	"sslplatform/internal/platform/database"
	"time"

	"gorm.io/gorm"

	"sslplatform/internal/platform/errors"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateCertificate(ctx context.Context, item *Certificate) error {
	return database.MapError(r.db.WithContext(ctx).Create(item).Error, "证书不存在")
}

func (r *Repository) SaveCertificate(ctx context.Context, item *Certificate) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(item).Error; err != nil {
			return err
		}
		return archive(tx, item)
	})
}

func (r *Repository) GetCertificate(ctx context.Context, tenantID, id uint) (*Certificate, error) {
	var item Certificate
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND id = ?", tenantID, id).First(&item).Error
	if err != nil {
		return nil, database.MapError(err, "证书不存在")
	}
	return &item, nil
}

func (r *Repository) ListCertificates(ctx context.Context, tenantID uint, page, size int, filter CertificateListFilter) ([]Certificate, int64, error) {
	q := r.db.WithContext(ctx).Model(&Certificate{}).Where("tenant_id = ?", tenantID)
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	if filter.Keyword != "" {
		like := "%" + filter.Keyword + "%"
		q = q.Where("name LIKE ? OR domains_json LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Certificate
	err := q.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return rows, total, err
}

func (r *Repository) DeleteCertificate(ctx context.Context, tenantID, id uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("tenant_id=? AND certificate_id=?", tenantID, id).Delete(&Version{}).Error; err != nil {
			return err
		}
		var jobs []ETLJob
		if err := tx.Where("tenant_id = ? AND certificate_id = ?", tenantID, id).Find(&jobs).Error; err != nil {
			return err
		}
		for _, job := range jobs {
			if err := tx.Exec("DELETE FROM schedules WHERE tenant_id = ? AND etl_job_id = ?", tenantID, job.ID).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("tenant_id = ? AND certificate_id = ?", tenantID, id).Delete(&ETLJob{}).Error; err != nil {
			return err
		}
		res := tx.Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&Certificate{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return apperror.New(404, "证书不存在")
		}
		return nil
	})
}

func (r *Repository) CreateJob(ctx context.Context, item *ETLJob) error {
	return database.MapError(r.db.WithContext(ctx).Create(item).Error, "流水线不存在")
}

func (r *Repository) SaveJob(ctx context.Context, item *ETLJob) error {
	return r.db.WithContext(ctx).Save(item).Error
}

func (r *Repository) GetJob(ctx context.Context, tenantID, id uint) (*ETLJob, error) {
	var item ETLJob
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND id = ?", tenantID, id).First(&item).Error
	if err != nil {
		return nil, database.MapError(err, "流水线不存在")
	}
	return &item, nil
}

func (r *Repository) JobByCertificate(ctx context.Context, tenantID, certificateID uint) (*ETLJob, error) {
	var item ETLJob
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND certificate_id = ?", tenantID, certificateID).Order("id asc").First(&item).Error
	if err != nil {
		return nil, database.MapError(err, "流水线不存在")
	}
	return &item, nil
}

func (r *Repository) ListJobs(ctx context.Context, tenantID uint, page, size int, filter JobListFilter) ([]ETLJob, int64, error) {
	q := r.db.WithContext(ctx).Model(&ETLJob{}).Where("tenant_id = ?", tenantID)
	if filter.CertificateID > 0 {
		q = q.Where("certificate_id = ?", filter.CertificateID)
	}
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []ETLJob
	err := q.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return rows, total, err
}

func (r *Repository) DeleteJob(ctx context.Context, tenantID, id uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM schedules WHERE tenant_id = ? AND etl_job_id = ?", tenantID, id).Error; err != nil {
			return err
		}
		res := tx.Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&ETLJob{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return apperror.New(404, "流水线不存在")
		}
		return nil
	})
}

func (r *Repository) CountCertificates(ctx context.Context, tenantID uint, status string) (int64, error) {
	q := r.db.WithContext(ctx).Model(&Certificate{}).Where("tenant_id = ?", tenantID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var n int64
	err := q.Count(&n).Error
	return n, err
}

func (r *Repository) Expiring(ctx context.Context, tenantID uint, before time.Time) ([]Certificate, error) {
	var rows []Certificate
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND not_after IS NOT NULL AND not_after <= ?", tenantID, before).
		Order("not_after asc,id asc").Limit(8).Find(&rows).Error
	return rows, err
}

func (r *Repository) CountExpiring(ctx context.Context, tenantID uint, before time.Time) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&Certificate{}).
		Where("tenant_id = ? AND not_after IS NOT NULL AND not_after <= ?", tenantID, before).
		Count(&n).Error
	return n, err
}

func (c *Certificate) BeforeSave(tx *gorm.DB) error {
	return database.Seal(tx, c.TenantID, "certificate", &c.KeyPEM)
}

func (c *Certificate) AfterSave(tx *gorm.DB) error {
	return database.Unseal(tx, c.TenantID, "certificate", &c.KeyPEM)
}

func (c *Certificate) AfterFind(tx *gorm.DB) error {
	return database.Unseal(tx, c.TenantID, "certificate", &c.KeyPEM)
}

func (r *Repository) createWithJob(ctx context.Context, c *Certificate) (*ETLJob, error) {
	job := &ETLJob{TenantID: c.TenantID, Name: "签发-" + c.Name, Pipeline: PipelineIssue, Status: JobIdle, ConfigJSON: "{}"}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(c).Error; err != nil {
			return err
		}
		if err := archive(tx, c); err != nil {
			return err
		}
		job.CertificateID = c.ID
		if err := tx.Create(job).Error; err != nil {
			return err
		}
		return ensurePlan(tx, c, job.ID)
	})
	return job, database.MapError(err, "证书不存在")
}

func ensurePlan(tx *gorm.DB, c *Certificate, job uint) error {
	if !c.AutoRenew || job == 0 || c.ACMEDataSourceID == 0 {
		return nil
	}
	var count int64
	if err := tx.Table("schedules").Where("tenant_id=? AND etl_job_id=?", c.TenantID, job).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	now := time.Now()
	next := time.Date(now.Year(), now.Month(), now.Day(), 3, 15, 0, 0, now.Location())
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return tx.Table("schedules").Create(map[string]any{"tenant_id": c.TenantID, "etl_job_id": job, "name": "续期-" + c.Name, "cron": "15 3 * * *", "enabled": true, "next_run_at": next, "created_at": now, "updated_at": now}).Error
}

func (r *Repository) saveSettings(ctx context.Context, c *Certificate, job uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(c).Error; err != nil {
			return err
		}
		return ensurePlan(tx, c, job)
	})
}

// 升级时保留已有材料。仅为已签发且明确允许续期的证书补建缺失计划。
func MigrateVersions(tx *gorm.DB) error {
	var rows []Certificate
	if err := tx.Where("key_pem <> ''").Find(&rows).Error; err != nil {
		return err
	}
	for i := range rows {
		c := &rows[i]
		if err := archive(tx, c); err != nil {
			return err
		}
		var job ETLJob
		if err := tx.Where("tenant_id=? AND certificate_id=?", c.TenantID, c.ID).Limit(1).Find(&job).Error; err != nil {
			return err
		}
		if err := ensurePlan(tx, c, job.ID); err != nil {
			return err
		}
	}
	return nil
}

// 重试只处理仍启用调度的最新任务。领取与创建后继任务原子提交。
func (r *Repository) retryDue(ctx context.Context) ([]uint, error) {
	var ids []uint
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []task.Task
		if err := tx.Where("retry_at <= ? AND status = ?", time.Now(), task.StatusFailed).Order("id").Limit(10).Find(&rows).Error; err != nil {
			return err
		}
		for _, old := range rows {
			claim := tx.Model(&old).Where("retry_at IS NOT NULL").UpdateColumn("retry_at", nil)
			if claim.Error != nil {
				return claim.Error
			}
			if claim.RowsAffected == 0 {
				continue
			}
			var ok int
			err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM schedules s JOIN etl_jobs j ON j.id=s.etl_job_id AND j.tenant_id=s.tenant_id
 JOIN certificates c ON c.id=j.certificate_id AND c.tenant_id=j.tenant_id
 WHERE s.enabled=1 AND c.auto_renew=1 AND c.tenant_id=? AND c.id=? AND j.id=?
 AND NOT EXISTS (SELECT 1 FROM tasks t WHERE t.tenant_id=c.tenant_id AND t.certificate_id=c.id AND t.id>?))`, old.TenantID, old.CertificateID, old.ETLJobID, old.ID).Scan(&ok).Error
			if err != nil {
				return err
			}
			if ok == 0 {
				continue
			}
			item := task.Task{TenantID: old.TenantID, ETLJobID: old.ETLJobID, CertificateID: old.CertificateID, Deploy: old.Deploy, Stage: "extract", Trigger: task.TriggerSchedule, Status: task.StatusPending, Attempt: old.Attempt + 1}
			if err := tx.Create(&item).Error; err != nil {
				return err
			}
			ids = append(ids, item.ID)
		}
		return nil
	})
	return ids, err
}
