package system

import (
	"encoding/json"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/captcha"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mailer"
	"github.com/ai-dashboad/ai-panel/backend/pkg/oauthx"
	"github.com/ai-dashboad/ai-panel/backend/pkg/secretbox"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	settingGlobal = "global"
	MaskedSecret  = "********"
)

var settingsBox = secretbox.Box{HKDFInfo: "ai-panel/system-settings/aes-256-gcm/v1", ErrPrefix: "system"}

// SMTPSettings is outgoing mail (console-editable; env AI_PANEL_SMTP_* is fallback).
type SMTPSettings struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	From     string `json:"from"`
	TLS      string `json:"tls"` // starttls | tls | none
}

// TurnstileSettings is Cloudflare Turnstile.
type TurnstileSettings struct {
	SiteKey string `json:"siteKey"`
	Secret  string `json:"secret"`
}

// OAuthProviderSettings is one OAuth app (github / google / discord).
type OAuthProviderSettings struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

// LoginThrottleSettings mirrors AI_PANEL_LOGIN_* (0 = use env/default).
type LoginThrottleSettings struct {
	MaxFails     int `json:"maxFails"`
	LockSeconds  int `json:"lockSeconds"`
	CaptchaAfter int `json:"captchaAfter"`
	IPMaxFails   int `json:"ipMaxFails"`
	IPRPM        int `json:"ipRpm"`
}

// LimitsSettings mirrors AI_PANEL_DEFAULT_* / AI_PANEL_USER_* / DEFAULT_MAX_TOKENS (0 = use env/builtin).
type LimitsSettings struct {
	DefaultRPM         int `json:"defaultRpm"`
	DefaultTPM         int `json:"defaultTpm"`
	DefaultConcurrency int `json:"defaultConcurrency"`
	UserRPM            int `json:"userRpm"`
	UserTPM            int `json:"userTpm"`
	UserConcurrency    int `json:"userConcurrency"`
	DefaultMaxTokens   int `json:"defaultMaxTokens"`
}

// RuntimeSettings is operator runtime knobs (0 = use env/builtin; health 0 = disabled when set in DB).
type RuntimeSettings struct {
	TrustedProxyHops       int `json:"trustedProxyHops"`
	HoldMaxAgeSec          int `json:"holdMaxAgeSec"`
	HoldJanitorIntervalSec int `json:"holdJanitorIntervalSec"`
	// HealthIntervalSec: 0 in DB = unset (env/default); negative stored as disabled is avoided —
	// use HealthDisabled. When HealthIntervalSec > 0, active probes run at that period.
	HealthIntervalSec int  `json:"healthIntervalSec"`
	HealthDisabled    bool `json:"healthDisabled"`
}

// AuthFeaturesSettings controls public signup and QR login (console-editable).
type AuthFeaturesSettings struct {
	// Registration: open (default) | invite (code required) | closed (admin creates users only).
	Registration string `json:"registration"`
	// QrDisabled: false (default) leaves QR login on; true hides it from auth/config.
	QrDisabled bool `json:"qrDisabled"`
}

// Settings is the operator config document stored in t_system_setting.
type Settings struct {
	PublicBaseURL string                           `json:"publicBaseUrl"`
	SMTP          SMTPSettings                     `json:"smtp"`
	Turnstile     TurnstileSettings                `json:"turnstile"`
	OAuth         map[string]OAuthProviderSettings `json:"oauth"`
	Login         LoginThrottleSettings            `json:"login"`
	Auth          AuthFeaturesSettings             `json:"auth"`
	Limits        LimitsSettings                   `json:"limits"`
	Runtime       RuntimeSettings                  `json:"runtime"`
}

func (s *Settings) ensureOAuth() {
	if s.OAuth == nil {
		s.OAuth = map[string]OAuthProviderSettings{}
	}
	for _, id := range oauthx.Order {
		if _, ok := s.OAuth[id]; !ok {
			s.OAuth[id] = OAuthProviderSettings{}
		}
	}
}

// encryptSecrets seals plaintext secrets in place.
func (s *Settings) encryptSecrets() error {
	s.ensureOAuth()
	if err := encryptField(&s.SMTP.Password); err != nil {
		return err
	}
	if err := encryptField(&s.Turnstile.Secret); err != nil {
		return err
	}
	for _, id := range oauthx.Order {
		p := s.OAuth[id]
		if err := encryptField(&p.ClientSecret); err != nil {
			return err
		}
		s.OAuth[id] = p
	}
	return nil
}

func encryptField(p *string) error {
	if p == nil || *p == "" || secretbox.IsEncrypted(*p) {
		return nil
	}
	enc, err := settingsBox.Encrypt(*p)
	if err != nil {
		return err
	}
	*p = enc
	return nil
}

func (s *Settings) decryptSecrets() {
	s.ensureOAuth()
	decryptField(&s.SMTP.Password)
	decryptField(&s.Turnstile.Secret)
	for _, id := range oauthx.Order {
		p := s.OAuth[id]
		decryptField(&p.ClientSecret)
		s.OAuth[id] = p
	}
}

func decryptField(p *string) {
	if p == nil || *p == "" || !secretbox.IsEncrypted(*p) {
		return
	}
	plain, err := settingsBox.Decrypt(*p)
	if err != nil {
		log.Printf("system: %v", err)
		*p = ""
		return
	}
	*p = plain
}

func adminView(s Settings) Settings {
	s.ensureOAuth()
	// Copy the OAuth map so masking does not mutate the caller's decrypted document.
	cp := make(map[string]OAuthProviderSettings, len(s.OAuth))
	for id, p := range s.OAuth {
		if p.ClientSecret != "" {
			p.ClientSecret = MaskedSecret
		}
		cp[id] = p
	}
	s.OAuth = cp
	if s.SMTP.Password != "" {
		s.SMTP.Password = MaskedSecret
	}
	if s.Turnstile.Secret != "" {
		s.Turnstile.Secret = MaskedSecret
	}
	return s
}

func mergeUpdate(old, in Settings) Settings {
	out := in
	out.ensureOAuth()
	old.ensureOAuth()
	if out.SMTP.Password == MaskedSecret {
		out.SMTP.Password = old.SMTP.Password
	}
	if out.Turnstile.Secret == MaskedSecret {
		out.Turnstile.Secret = old.Turnstile.Secret
	}
	for _, id := range oauthx.Order {
		op, np := old.OAuth[id], out.OAuth[id]
		if np.ClientSecret == MaskedSecret {
			np.ClientSecret = op.ClientSecret
		}
		out.OAuth[id] = np
	}
	return out
}

// Load reads decrypted settings from DB (empty document when missing).
func Load(db *gorm.DB) Settings {
	var s Settings
	if db == nil {
		s.ensureOAuth()
		return s
	}
	var row data.SystemSetting
	if err := db.Where("setting_key = ?", settingGlobal).Limit(1).Find(&row).Error; err == nil && row.ID != 0 {
		_ = json.Unmarshal([]byte(row.Value), &s)
	}
	s.decryptSecrets()
	s.ensureOAuth()
	return s
}

// Save encrypts secrets and upserts the global document.
func Save(db *gorm.DB, s Settings) error {
	s.ensureOAuth()
	if err := s.encryptSecrets(); err != nil {
		return err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	row := data.SystemSetting{Key: settingGlobal, Value: string(b), UpdatedAt: time.Now()}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "setting_key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
	}).Create(&row).Error
}

// ---- effective cache (DB overrides env) ----

type effectiveCache struct {
	mu   sync.RWMutex
	gen  uint64
	db   *gorm.DB
	snap Settings
	at   time.Time
}

var effCache effectiveCache

// Invalidate forces the next Effective() call to reload from DB.
func Invalidate() {
	effCache.mu.Lock()
	effCache.gen++
	effCache.at = time.Time{}
	effCache.mu.Unlock()
}

// Effective returns decrypted DB settings (cached ~2s). Safe for hot paths.
func Effective(db *gorm.DB) Settings {
	effCache.mu.RLock()
	if db == effCache.db && !effCache.at.IsZero() && time.Since(effCache.at) < 2*time.Second {
		s := effCache.snap
		effCache.mu.RUnlock()
		return s
	}
	effCache.mu.RUnlock()

	s := Load(db)
	effCache.mu.Lock()
	effCache.db = db
	effCache.snap = s
	effCache.at = time.Now()
	effCache.mu.Unlock()
	return s
}

// PublicBaseURL returns the configured public origin: DB, then AI_PANEL_PUBLIC_URL, else "".
func PublicBaseURL(db *gorm.DB) string {
	if db != nil {
		if u := strings.TrimRight(strings.TrimSpace(Effective(db).PublicBaseURL), "/"); u != "" {
			return u
		}
	}
	return strings.TrimRight(strings.TrimSpace(os.Getenv("AI_PANEL_PUBLIC_URL")), "/")
}

// Mailer returns an SMTP sender from DB settings, falling back to env.
// Never returns a typed-nil interface (callers may check == nil).
func Mailer(db *gorm.DB) mailer.Sender {
	if db != nil {
		s := Effective(db).SMTP
		if cfg := smtpConfig(s); cfg != nil {
			return mailer.New(*cfg)
		}
	}
	if m := mailer.FromEnv(); m != nil {
		return m
	}
	return nil
}

func smtpConfig(s SMTPSettings) *mailer.Config {
	host := strings.TrimSpace(s.Host)
	from := strings.TrimSpace(s.From)
	if host == "" || from == "" {
		return nil
	}
	mode := strings.ToLower(strings.TrimSpace(s.TLS))
	switch mode {
	case mailer.TLSStartTLS, mailer.TLSImplicit, mailer.TLSNone:
	default:
		mode = mailer.TLSStartTLS
	}
	port := s.Port
	if port <= 0 || port >= 65536 {
		port = 587
		if mode == mailer.TLSImplicit {
			port = 465
		}
	}
	return &mailer.Config{
		Host: host, Port: port, From: from, TLS: mode,
		User: s.User, Password: s.Password,
	}
}

// Captcha returns Turnstile from DB, else env.
// Never returns a typed-nil interface (callers may check == nil).
func Captcha(db *gorm.DB) captcha.Verifier {
	if db != nil {
		t := Effective(db).Turnstile
		site, secret := strings.TrimSpace(t.SiteKey), strings.TrimSpace(t.Secret)
		if site != "" && secret != "" {
			return captcha.NewTurnstile(site, secret, "", nil)
		}
	}
	if v := captcha.FromEnv(); v != nil {
		return v
	}
	return nil
}

// OAuthProviders returns configured OAuth apps (DB credentials override env per field).
func OAuthProviders(db *gorm.DB) map[string]*oauthx.Provider {
	overlay := map[string]string{}
	if db != nil {
		s := Effective(db)
		s.ensureOAuth()
		for _, id := range oauthx.Order {
			p := s.OAuth[id]
			if idv := strings.TrimSpace(p.ClientID); idv != "" {
				overlay[oauthx.EnvName(id, "CLIENT_ID")] = idv
			}
			if sec := strings.TrimSpace(p.ClientSecret); sec != "" {
				overlay[oauthx.EnvName(id, "CLIENT_SECRET")] = sec
			}
		}
	}
	return oauthx.FromEnv(func(k string) string {
		if v, ok := overlay[k]; ok && v != "" {
			return v
		}
		return os.Getenv(k)
	})
}

// LoginOverride returns positive login-throttle overrides from DB (0 = unset).
func LoginOverride(db *gorm.DB) LoginThrottleSettings {
	if db == nil {
		return LoginThrottleSettings{}
	}
	return Effective(db).Login
}

const (
	RegistrationOpen   = "open"
	RegistrationInvite = "invite"
	RegistrationClosed = "closed"
)

// RegistrationMode returns open | invite | closed (default open).
func RegistrationMode(db *gorm.DB) string {
	if db == nil {
		return RegistrationOpen
	}
	switch strings.ToLower(strings.TrimSpace(Effective(db).Auth.Registration)) {
	case RegistrationInvite:
		return RegistrationInvite
	case RegistrationClosed:
		return RegistrationClosed
	default:
		return RegistrationOpen
	}
}

// QrLoginEnabled is true unless the operator disabled QR in system settings.
func QrLoginEnabled(db *gorm.DB) bool {
	if db == nil {
		return true
	}
	return !Effective(db).Auth.QrDisabled
}

// InitSecrets seals plaintext system secrets after a key is configured.
func InitSecrets(db *gorm.DB) {
	material, _ := secretbox.KeyMaterial()
	if material == "" {
		log.Printf("WARN system: neither %s nor %s is set; system setting secrets are stored in PLAINTEXT in t_system_setting",
			secretbox.EnvSecretKey, secretbox.EnvJWTSecret)
		return
	}
	var row data.SystemSetting
	if err := db.Where("setting_key = ?", settingGlobal).Limit(1).Find(&row).Error; err != nil || row.ID == 0 {
		return
	}
	var s Settings
	if json.Unmarshal([]byte(row.Value), &s) != nil {
		return
	}
	plain := false
	s.ensureOAuth()
	check := func(v string) {
		if v != "" && !secretbox.IsEncrypted(v) {
			plain = true
		}
	}
	check(s.SMTP.Password)
	check(s.Turnstile.Secret)
	for _, p := range s.OAuth {
		check(p.ClientSecret)
	}
	if !plain {
		return
	}
	s.decryptSecrets() // no-op for plaintext
	if err := Save(db, s); err != nil {
		log.Printf("WARN system: secret migration failed: %v", err)
		return
	}
	Invalidate()
	log.Printf("system: encrypted plaintext secret values at rest")
}

// EnvIntHint documents current env default for the admin UI (read-only hint).
func EnvIntHint(name string, def int) int {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}
