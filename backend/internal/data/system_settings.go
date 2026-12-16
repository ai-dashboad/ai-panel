package data

import "time"

// SystemSetting is a key/value row for panel-wide operator config (SMTP, public URL,
// Turnstile, OAuth, login throttle). Key "global" holds one JSON document.
type SystemSetting struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Key       string    `gorm:"column:setting_key;uniqueIndex;size:64;not null" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (SystemSetting) TableName() string { return "t_system_setting" }
