package data

import (
	"time"

	"gorm.io/gorm"
)

// Auth alternative-login feature group (passkeys/WebAuthn, QR login, OAuth identities).
// Owner: auth-alt. Add model structs in this file, list them in authAltModels(), never edit
// migration v3 after it has shipped (append a new migration instead).
//
// Portability notes (sqlite + postgres): every string column has an explicit size, long JSON is
// `type:text`, no database-specific defaults, no RETURNING reliance. Secrets (QR codes, poll
// tokens, challenge ids) are stored only as SHA-256 hex digests where the raw value is a bearer
// credential.

func authAltModels() []interface{} {
	return []interface{}{
		&PasskeyCredential{},
		&AuthChallenge{},
		&QRLogin{},
		&OAuthIdentity{},
		&OAuthState{},
	}
}

func migrateV3AuthAlt(tx *gorm.DB) error { return tx.AutoMigrate(authAltModels()...) }

// PasskeyCredential is one registered WebAuthn credential of a user.
type PasskeyCredential struct {
	ID     int64 `gorm:"primaryKey"`
	UserID int64 `gorm:"index;not null"`
	// CredentialID is the base64url (no padding) credential id, globally unique.
	CredentialID string `gorm:"uniqueIndex;size:512;not null"`
	// UserHandle is the base64url WebAuthn user handle (random, stable per user, shared by all of
	// the user's credentials). Never contains PII.
	UserHandle string `gorm:"index;size:128;not null"`
	Name       string `gorm:"size:100"`
	// CredentialJSON is the serialised webauthn.Credential (public key, flags, transports...).
	CredentialJSON string `gorm:"type:text;not null"`
	// SignCount mirrors Authenticator.SignCount and is the authority for rollback detection; it is
	// updated with a compare-and-set so concurrent assertions cannot both advance it.
	SignCount  int64 `gorm:"not null;default:0"`
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

func (PasskeyCredential) TableName() string { return "t_passkey_credential" }

// AuthChallenge is a single-use, server-side WebAuthn ceremony session (5 minutes).
type AuthChallenge struct {
	ID int64 `gorm:"primaryKey"`
	// TokenHash is hex(sha256(sessionId)); the session id itself is only known to the client.
	TokenHash string `gorm:"uniqueIndex;size:64;not null"`
	// Kind: passkey_register | passkey_login.
	Kind string `gorm:"size:32;not null"`
	// UserID: the registering user, or the user named in a username login; 0 for discoverable.
	UserID    int64     `gorm:"not null;default:0"`
	Data      string    `gorm:"type:text;not null"` // JSON webauthn.SessionData (+ metadata)
	ExpiresAt time.Time `gorm:"index;not null"`
	CreatedAt time.Time
}

func (AuthChallenge) TableName() string { return "t_auth_challenge" }

// QRLogin is one "approve this login from a signed-in device" request.
//
// State machine: pending -> scanned -> approved | denied; any non-terminal state -> expired by
// time; approved -> consumed when the poller collects the session (once).
type QRLogin struct {
	ID int64 `gorm:"primaryKey"`
	// CodeHash = hex(sha256(code)); PollHash = hex(sha256(pollToken)).
	CodeHash string `gorm:"uniqueIndex;size:64;not null"`
	PollHash string `gorm:"size:64;not null"`
	State    string `gorm:"size:16;not null;index"`
	// UserID is the approver; set when the code is scanned, never changes afterwards.
	UserID int64 `gorm:"not null;default:0"`
	// Requesting device (the screen that shows the QR code).
	ReqIP      string `gorm:"size:64"`
	ReqUA      string `gorm:"size:255"`
	ReqBrowser string `gorm:"size:64"`
	ReqOS      string `gorm:"size:64"`
	// Approver device that scanned the code (kept for audit only; never returned to the poller).
	ScanIP    string    `gorm:"size:64"`
	ExpiresAt time.Time `gorm:"index;not null"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (QRLogin) TableName() string { return "t_qr_login" }

// OAuthIdentity links an external provider account to a local user.
type OAuthIdentity struct {
	ID       int64  `gorm:"primaryKey"`
	UserID   int64  `gorm:"not null;uniqueIndex:ux_oauth_user_provider"`
	Provider string `gorm:"size:32;not null;uniqueIndex:ux_oauth_user_provider;uniqueIndex:ux_oauth_provider_subject"`
	Subject  string `gorm:"size:191;not null;uniqueIndex:ux_oauth_provider_subject"`
	Login    string `gorm:"size:128"` // provider username/handle, display only
	Email    string `gorm:"size:128"` // provider email at link time, display only
	// DisplayName shown in the security settings (e.g. "octocat").
	DisplayName string `gorm:"size:128"`
	CreatedAt   time.Time
	LastLoginAt *time.Time
}

func (OAuthIdentity) TableName() string { return "t_oauth_identity" }

// OAuthState is a one-time OAuth authorization request (10 minutes). The browser only holds a
// signed cookie containing Nonce; everything else (PKCE verifier, redirect, link target) stays here.
type OAuthState struct {
	ID          int64     `gorm:"primaryKey"`
	Nonce       string    `gorm:"uniqueIndex;size:64;not null"`
	Provider    string    `gorm:"size:32;not null"`
	Mode        string    `gorm:"size:16;not null"` // login | link
	UserID      int64     `gorm:"not null;default:0"`
	Verifier    string    `gorm:"size:128"`
	RedirectURI string    `gorm:"size:512"` // OAuth redirect_uri sent to the provider
	Redirect    string    `gorm:"size:512"` // SPA path to return to
	ExpiresAt   time.Time `gorm:"index;not null"`
	CreatedAt   time.Time
}

func (OAuthState) TableName() string { return "t_oauth_state" }
