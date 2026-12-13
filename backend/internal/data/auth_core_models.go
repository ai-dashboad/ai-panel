package data

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Auth core feature group (login throttling/events, password reset, TOTP 2FA, recovery codes).
// Owner: auth-core. Add model structs in this file, list them in authCoreModels(), never edit
// migration v2 after it has shipped (append a new migration instead).
//
// All models are portable across SQLite and PostgreSQL: no database-specific types, booleans are
// Go bools, times are time.Time (written in UTC by the service), secrets are hashed or sealed.

// LoginEvent is one sign-in attempt of a known user (successful or failed). Unknown-account
// attempts are NOT stored (they only touch LoginThrottle).
type LoginEvent struct {
	ID        int64     `gorm:"primaryKey"`
	UserID    int64     `gorm:"not null;index:idx_login_event_user_time,priority:1;index:idx_login_event_device,priority:1"`
	CreatedAt time.Time `gorm:"index:idx_login_event_user_time,priority:2"`
	Method    string    `gorm:"size:48;not null"` // password | mfa | passkey | qr | oauth:<provider>
	Success   bool      `gorm:"not null"`
	IP        string    `gorm:"size:64"`
	UserAgent string    `gorm:"size:255"`
	// DeviceKey = sha256(UA family + "|" + IP network). A successful login whose key was never seen
	// for the user is a "new device".
	DeviceKey string `gorm:"size:64;index:idx_login_event_device,priority:2"`
	NewDevice bool   `gorm:"not null"`
}

func (LoginEvent) TableName() string { return "t_login_event" }

// LoginThrottle holds the failure counter / lock of one subject: "a:<sha256(lower(account))>",
// "i:<ip>" or "r:<userId>" (re-authentication on security settings). Shared by every node through
// the database.
type LoginThrottle struct {
	Key         string    `gorm:"column:throttle_key;primaryKey;size:80"`
	Fails       int       `gorm:"not null;default:0"`
	WindowStart time.Time // first failure of the current window
	LockedUntil time.Time // zero = not locked
	UpdatedAt   time.Time `gorm:"index"`
}

func (LoginThrottle) TableName() string { return "t_login_throttle" }

// AcctThrottleKey is the t_login_throttle key of a typed account identifier (username or e-mail,
// case-insensitive). The user service counts failures under it; the admin password reset clears it.
func AcctThrottleKey(ident string) string {
	h := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(ident))))
	return "a:" + hex.EncodeToString(h[:])
}

// PasswordResetToken is a single-use reset link. Only the SHA-256 of the token is stored.
type PasswordResetToken struct {
	ID        int64     `gorm:"primaryKey"`
	UserID    int64     `gorm:"not null;index"`
	TokenHash string    `gorm:"size:64;not null;uniqueIndex"`
	ExpiresAt time.Time `gorm:"not null"`
	UsedAt    *time.Time
	CreatedAt time.Time `gorm:"index"`
	IP        string    `gorm:"size:64"`
}

func (PasswordResetToken) TableName() string { return "t_account_recovery_token" }

// UserTOTP is the TOTP enrolment of a user (one row per user). Secret is sealed with
// pkg/secretbox ("enc:v1:..."). Enabled=false means setup is pending confirmation.
type UserTOTP struct {
	ID        int64  `gorm:"primaryKey"`
	UserID    int64  `gorm:"not null;uniqueIndex"`
	Secret    string `gorm:"size:512;not null"`
	Enabled   bool   `gorm:"not null"`
	LastStep  int64  `gorm:"not null;default:0"` // last accepted 30 s step: a code is never accepted twice
	CreatedAt time.Time
	EnabledAt *time.Time
}

func (UserTOTP) TableName() string { return "t_user_totp" }

// RecoveryCode is a single-use backup code. Only the SHA-256 of the normalised code is stored.
type RecoveryCode struct {
	ID        int64  `gorm:"primaryKey"`
	UserID    int64  `gorm:"not null;index:idx_recovery_code_user_hash,priority:1"`
	CodeHash  string `gorm:"size:64;not null;index:idx_recovery_code_user_hash,priority:2"`
	UsedAt    *time.Time
	CreatedAt time.Time
}

func (RecoveryCode) TableName() string { return "t_recovery_code" }

func authCoreModels() []interface{} {
	return []interface{}{
		&LoginEvent{},
		&LoginThrottle{},
		&PasswordResetToken{},
		&UserTOTP{},
		&RecoveryCode{},
	}
}

func migrateV2AuthCore(tx *gorm.DB) error { return tx.AutoMigrate(authCoreModels()...) }
