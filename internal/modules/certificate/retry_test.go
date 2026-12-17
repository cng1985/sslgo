package certificate

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"sslplatform/internal/modules/notify"
	"sslplatform/internal/modules/task"
	"sslplatform/internal/platform/database"
)

func TestRecoveryAndFailureNotifications(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := gorm.Open(sqlite.Open(path))
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := db.DB()
	defer conn.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(database.InstallKey(db, path+".material-key"))
	must(db.AutoMigrate(&Certificate{}, &Version{}, &ETLJob{}, &task.Task{}, &notify.Channel{}, &notify.Delivery{}))
	must(db.Exec("CREATE TABLE schedules(tenant_id INTEGER,etl_job_id INTEGER,name TEXT,cron TEXT,enabled INTEGER,next_run_at DATETIME,created_at DATETIME,updated_at DATETIME)").Error)
	for _, id := range []uint{1, 2} {
		must(db.Create(&notify.Channel{TenantID: id, Name: "demo", Enabled: true}).Error)
	}
	repo := NewRepository(db)
	c := &Certificate{TenantID: 1, Name: "test", AutoRenew: true, ACMEDataSourceID: 5}
	job, err := repo.createWithJob(t.Context(), c)
	must(err)
	jobs := task.NewRepository(db)
	item := task.Task{TenantID: 1, ETLJobID: job.ID, CertificateID: c.ID, Stage: "transform", Trigger: task.TriggerSchedule, Status: task.StatusRunning}
	must(jobs.Create(t.Context(), &item))
	must(task.RecoverInterrupted(db))
	must(task.RecoverInterrupted(db))
	row, err := jobs.GetByID(t.Context(), item.ID)
	must(err)
	if row.RetryAt == nil || row.RetryAt.Before(time.Now().Add(4*time.Minute)) {
		t.Fatal("未设置自动重试")
	}
	for attempt := 1; attempt <= 2; attempt++ {
		must(db.Model(row).Update("retry_at", time.Now().Add(-time.Minute)).Error)
		ids, err := repo.retryDue(t.Context())
		must(err)
		if len(ids) != 1 {
			t.Fatal("领取重试失败", ids)
		}
		row, err = jobs.GetByID(t.Context(), ids[0])
		must(err)
		if int(row.Attempt) != attempt {
			t.Fatal(row.Attempt)
		}
		row.Status = task.StatusFailed
		must(jobs.Save(t.Context(), row))
	}
	if row.RetryAt != nil {
		t.Fatal("超过重试次数")
	}
	for _, stage := range []string{"transform", "load"} {
		must(jobs.Save(t.Context(), &task.Task{TenantID: 1, ETLJobID: job.ID, CertificateID: c.ID, Stage: stage, Trigger: task.TriggerManual, Status: task.StatusFailed}))
	}
	var events []notify.Delivery
	must(db.Order("id").Find(&events).Error)
	if len(events) != 5 {
		t.Fatal("通知重复或丢失", len(events))
	}
	for i, status := range []string{"renew_failed", "renew_failed", "renew_failed", "issue_failed", "deploy_failed"} {
		if events[i].TenantID != 1 || events[i].Status != status || events[i].ChannelID != 1 {
			t.Fatal(events[i])
		}
	}
}
