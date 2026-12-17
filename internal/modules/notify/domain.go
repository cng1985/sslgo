package notify

import (
	"time"

	"sslplatform/internal/platform/domain"
)

// Channel 仅返回可展示字段。目标 URL、签名密钥和 SMTP 密码保存在密文中。
type Channel struct {
	domain.Record
	TenantID   uint       `json:"-" gorm:"not null;uniqueIndex:notification_name"`
	Name       string     `json:"name" gorm:"not null;uniqueIndex:notification_name"`
	Kind       string     `json:"kind"`
	Enabled    bool       `json:"enabled"`
	Target     string     `json:"target"`
	SMTPHost   string     `json:"smtpHost"`
	Port       int        `json:"port"`
	Username   string     `json:"username"`
	From       string     `json:"from"`
	To         string     `json:"to"`
	Signed     bool       `json:"signed"`
	Ciphertext []byte     `json:"-"`
	LastAt     *time.Time `json:"lastAt"`
	LastResult string     `json:"lastResult"`
}

type Request struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Enabled     bool   `json:"enabled"`
	URL         string `json:"url"`
	Secret      string `json:"secret"`
	ClearSecret bool   `json:"clearSecret"`
	SMTPHost    string `json:"smtpHost"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	From        string `json:"from"`
	To          string `json:"to"`
}

type credentials struct{ URL, Secret, Password string }

type Event struct {
	Host      string     `json:"host"`
	Status    string     `json:"status"`
	Message   string     `json:"message"`
	NotAfter  *time.Time `json:"notAfter"`
	CheckedAt time.Time  `json:"checkedAt"`
}

type Delivery struct {
	ID        uint `gorm:"primaryKey"`
	TenantID  uint `gorm:"index"`
	ChannelID uint `gorm:"index"`
	MonitorID uint `gorm:"index"`
	Event     `gorm:"embedded"`
	Attempts  int
	Due       time.Time `gorm:"index"`
}
