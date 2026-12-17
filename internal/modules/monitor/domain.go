package monitor

import (
	"time"

	"sslplatform/internal/platform/domain"
)

type Settings struct {
	Host            string `json:"host" gorm:"not null;uniqueIndex:monitor_host"`
	WarnDays        int    `json:"warnDays"`
	IntervalMinutes int    `json:"intervalMinutes"`
	Enabled         bool   `json:"enabled" gorm:"index:monitor_due"`
}

type Result struct {
	Status   string     `json:"status"`
	Message  string     `json:"message"`
	Issuer   string     `json:"issuer"`
	NotAfter *time.Time `json:"notAfter"`
}

type Monitor struct {
	domain.Record
	TenantID  uint `gorm:"not null;uniqueIndex:monitor_host" json:"-"`
	Settings  `gorm:"embedded"`
	Result    `gorm:"embedded"`
	CheckedAt *time.Time `json:"checkedAt"`
	NextCheck *time.Time `json:"nextCheck" gorm:"index:monitor_due"`
	Revision  int64      `json:"-"`
}

type Search struct {
	Page    int    `json:"page"`
	Size    int    `json:"size"`
	Keyword string `json:"keyword"`
	Status  string `json:"status"`
}

type Request struct {
	ID uint `json:"id"`
	Settings
}
