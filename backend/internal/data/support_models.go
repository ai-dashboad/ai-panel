package data

import (
	"time"

	"gorm.io/gorm"
)

// Support / customer-communication feature group (see docs/SUPPORT.md): per-user contact
// bindings (Telegram / Discord), one-time bind codes, notification preferences and the
// notification delivery log. Helpdesk credentials live in SupportSetting (encrypted JSON).
//
// Owner: support. Add model structs here, list them in supportModels(), and never edit
// migration v4 after it has shipped (append a new migration instead).
//
// Portability (sqlite + postgres): explicit string sizes, long text as `type:text`, no
// database-specific defaults.

func supportModels() []interface{} {
	return []interface{}{
		&SupportSetting{},
		&ContactIdentity{},
		&ContactBindCode{},
		&NotificationPref{},
		&NotificationLog{},
		&SupportChannelThread{},
	}
}

func migrateV4Support(tx *gorm.DB) error { return tx.AutoMigrate(supportModels()...) }

// SupportSetting is a key/value table; the only key today is "global" (JSON, secrets sealed
// with pkg/secretbox under the support HKDF domain).
type SupportSetting struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Key       string    `gorm:"column:setting_key;uniqueIndex;size:64;not null" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (SupportSetting) TableName() string { return "t_support_setting" }

// Contact channels.
const (
	ContactTelegram = "telegram"
	ContactDiscord  = "discord"
)

// ContactIdentity links a user to one external chat identity. A user has at most one identity
// per channel and an external id belongs to at most one user (so a chat cannot be hijacked by
// a second account; the first account must unlink it).
type ContactIdentity struct {
	ID         int64     `gorm:"primaryKey"`
	UserID     int64     `gorm:"not null;uniqueIndex:ux_contact_user_channel"`
	Channel    string    `gorm:"size:16;not null;uniqueIndex:ux_contact_user_channel;uniqueIndex:ux_contact_channel_ext"`
	ExternalID string    `gorm:"size:64;not null;uniqueIndex:ux_contact_channel_ext"`
	Handle     string    `gorm:"size:128"`
	Locale     string    `gorm:"size:16"`
	OptIn      bool      `gorm:"not null"`
	VerifiedAt time.Time `gorm:"not null"`
	CreatedAt  time.Time
}

func (ContactIdentity) TableName() string { return "t_contact_identity" }

// ContactBindCode is a single-use, short-lived proof that an authenticated user started a
// binding. Only the SHA-256 hex of the code is stored.
type ContactBindCode struct {
	ID        int64     `gorm:"primaryKey"`
	CodeHash  string    `gorm:"uniqueIndex;size:64;not null"`
	UserID    int64     `gorm:"index;not null"`
	Channel   string    `gorm:"size:16;not null"`
	ExpiresAt time.Time `gorm:"index;not null"`
	UsedAt    *time.Time
	CreatedAt time.Time
}

func (ContactBindCode) TableName() string { return "t_contact_bind_code" }

// NotificationPref is an explicit per-event opt-out/opt-in. No row = enabled.
type NotificationPref struct {
	ID      int64  `gorm:"primaryKey"`
	UserID  int64  `gorm:"not null;uniqueIndex:ux_notify_pref"`
	Event   string `gorm:"size:32;not null;uniqueIndex:ux_notify_pref"`
	Enabled bool   `gorm:"not null"`
}

func (NotificationPref) TableName() string { return "t_notification_pref" }

// NotificationLog records every delivery attempt (and is the dedupe source).
type NotificationLog struct {
	ID     int64  `gorm:"primaryKey" json:"id"`
	UserID int64  `gorm:"index;not null;default:0" json:"userId"`
	Event  string `gorm:"size:32;not null;index" json:"event"`
	// Channel: telegram | email | webhook
	Channel string `gorm:"size:16;not null" json:"channel"`
	// Status: sent | failed | skipped
	Status    string    `gorm:"size:16;not null" json:"status"`
	Error     string    `gorm:"size:512" json:"error"`
	DedupKey  string    `gorm:"size:96;index" json:"-"`
	CreatedAt time.Time `gorm:"index" json:"createdAt"`
}

func (NotificationLog) TableName() string { return "t_notification_log" }

// SupportChannelThread maps an external chat thread (e.g. Discord DM / channel thread)
// to a Chatwoot conversation for the Discord ↔ Chatwoot relay.
type SupportChannelThread struct {
	ID                     int64     `gorm:"primaryKey"`
	Channel                string    `gorm:"size:16;not null;uniqueIndex:ux_support_thread"`
	ExternalThreadID       string    `gorm:"size:64;not null;uniqueIndex:ux_support_thread"`
	ChatwootConversationID int64     `gorm:"not null;index"`
	UserID                 int64     `gorm:"index;not null;default:0"`
	UpdatedAt              time.Time `gorm:"not null"`
	CreatedAt              time.Time
}

func (SupportChannelThread) TableName() string { return "t_support_channel_thread" }
