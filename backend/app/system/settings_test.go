package system

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/secretbox"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var dbSeq atomic.Int64

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	t.Setenv(secretbox.EnvSecretKey, "system-settings-test-secret-key")
	t.Setenv(secretbox.EnvJWTSecret, "")
	dsn := fmt.Sprintf("file:system_settings_%d?mode=memory&cache=shared", dbSeq.Add(1))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&data.SystemSetting{}, &data.User{}); err != nil {
		t.Fatal(err)
	}
	Invalidate()
	t.Cleanup(Invalidate)
	return db
}

func TestSettingsRoundTripMask(t *testing.T) {
	db := testDB(t)
	in := Settings{
		PublicBaseURL: "https://panel.example.com",
		SMTP: SMTPSettings{
			Host: "smtp.example.com", Port: 587, User: "u", Password: "secret-pass",
			From: "noreply@example.com", TLS: "starttls",
		},
		Turnstile: TurnstileSettings{SiteKey: "site", Secret: "turn-secret"},
		OAuth: map[string]OAuthProviderSettings{
			"github": {ClientID: "gh-id", ClientSecret: "gh-secret"},
		},
		Login: LoginThrottleSettings{MaxFails: 7, CaptchaAfter: 2},
	}
	if err := Save(db, in); err != nil {
		t.Fatal(err)
	}
	Invalidate()

	loaded := Load(db)
	if loaded.PublicBaseURL != "https://panel.example.com" || loaded.SMTP.Password != "secret-pass" {
		t.Fatalf("decrypt round-trip failed: %+v", loaded.SMTP)
	}
	if loaded.OAuth["github"].ClientSecret != "gh-secret" {
		t.Fatalf("oauth secret: %q", loaded.OAuth["github"].ClientSecret)
	}

	view := adminView(loaded)
	if view.SMTP.Password != MaskedSecret || view.Turnstile.Secret != MaskedSecret || view.OAuth["github"].ClientSecret != MaskedSecret {
		t.Fatalf("admin view must mask secrets: %+v", view)
	}

	// Masked put keeps previous secrets.
	merged := mergeUpdate(loaded, Settings{
		PublicBaseURL: "https://panel.example.com",
		SMTP:          SMTPSettings{Host: "smtp.example.com", Port: 587, From: "noreply@example.com", Password: MaskedSecret},
		Turnstile:     TurnstileSettings{SiteKey: "site", Secret: MaskedSecret},
		OAuth:         map[string]OAuthProviderSettings{"github": {ClientID: "gh-id", ClientSecret: MaskedSecret}},
	})
	if merged.SMTP.Password != "secret-pass" || merged.OAuth["github"].ClientSecret != "gh-secret" {
		t.Fatalf("mask merge lost secrets: %+v", merged)
	}

	var row data.SystemSetting
	if err := db.Where("setting_key = ?", settingGlobal).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	_ = json.Unmarshal([]byte(row.Value), &raw)
	smtp := raw["smtp"].(map[string]any)
	if pw, _ := smtp["password"].(string); pw == "secret-pass" || pw == "" {
		t.Fatalf("password must be sealed at rest, got %q", pw)
	}
	if !secretbox.IsEncrypted(smtp["password"].(string)) {
		t.Fatalf("expected enc: prefix, got %q", smtp["password"])
	}
}

func TestResolverDBOverridesEnv(t *testing.T) {
	db := testDB(t)
	t.Setenv("AI_PANEL_PUBLIC_URL", "https://env.example.com")
	t.Setenv("AI_PANEL_SMTP_HOST", "env-smtp")
	t.Setenv("AI_PANEL_SMTP_FROM", "env@example.com")
	t.Setenv("AI_PANEL_TURNSTILE_SITE_KEY", "env-site")
	t.Setenv("AI_PANEL_TURNSTILE_SECRET", "env-secret")
	t.Setenv("AI_PANEL_OAUTH_GITHUB_CLIENT_ID", "env-gh")
	t.Setenv("AI_PANEL_OAUTH_GITHUB_CLIENT_SECRET", "env-gh-sec")

	if got := PublicBaseURL(db); got != "https://env.example.com" {
		t.Fatalf("env fallback: got %q", got)
	}
	if Mailer(db) == nil || Captcha(db) == nil {
		t.Fatal("env mailer/captcha should be available")
	}
	if _, ok := OAuthProviders(db)["github"]; !ok {
		t.Fatal("env oauth github missing")
	}

	if err := Save(db, Settings{
		PublicBaseURL: "https://db.example.com",
		SMTP:          SMTPSettings{Host: "db-smtp", Port: 587, From: "db@example.com", Password: "p"},
		Turnstile:     TurnstileSettings{SiteKey: "db-site", Secret: "db-secret"},
		OAuth:         map[string]OAuthProviderSettings{"github": {ClientID: "db-gh", ClientSecret: "db-gh-sec"}},
		Login:         LoginThrottleSettings{MaxFails: 9},
	}); err != nil {
		t.Fatal(err)
	}
	Invalidate()

	if got := PublicBaseURL(db); got != "https://db.example.com" {
		t.Fatalf("db public url: got %q", got)
	}
	if Mailer(db) == nil {
		t.Fatal("db mailer nil")
	}
	cap := Captcha(db)
	if cap == nil || cap.SiteKey() != "db-site" {
		t.Fatalf("db captcha: %+v", cap)
	}
	gh := OAuthProviders(db)["github"]
	if gh == nil || gh.ClientID != "db-gh" || gh.ClientSecret != "db-gh-sec" {
		t.Fatalf("db oauth: %+v", gh)
	}
	if ov := LoginOverride(db); ov.MaxFails != 9 {
		t.Fatalf("login override: %+v", ov)
	}
}

func TestRuntimeAndLimitsOverrides(t *testing.T) {
	db := testDB(t)
	t.Setenv("AI_PANEL_DEFAULT_RPM", "100")
	t.Setenv("AI_PANEL_TRUSTED_PROXY_HOPS", "2")
	t.Setenv("AI_PANEL_HOLD_MAX_AGE", "5m")
	t.Setenv("AI_PANEL_HEALTH_INTERVAL", "30")

	cfg := RateLimitConfig(db)
	if cfg.KeyDefault.RPM != 100 {
		t.Fatalf("env rpm: %d", cfg.KeyDefault.RPM)
	}
	if TrustedProxyHops(db) != 2 {
		t.Fatalf("env hops")
	}
	if HoldMaxAge(db) != 5*time.Minute {
		t.Fatalf("env hold age: %s", HoldMaxAge(db))
	}
	if d, ok := HealthInterval(db); !ok || d != 30*time.Second {
		t.Fatalf("env health: %v %v", d, ok)
	}

	if err := Save(db, Settings{
		Limits:  LimitsSettings{DefaultRPM: 333, DefaultMaxTokens: 2048},
		Runtime: RuntimeSettings{TrustedProxyHops: 4, HoldMaxAgeSec: 120, HealthDisabled: true},
	}); err != nil {
		t.Fatal(err)
	}
	Invalidate()

	cfg = RateLimitConfig(db)
	if cfg.KeyDefault.RPM != 333 {
		t.Fatalf("db rpm: %d", cfg.KeyDefault.RPM)
	}
	if DefaultMaxTokens(db) != 2048 {
		t.Fatalf("db max tokens: %d", DefaultMaxTokens(db))
	}
	if TrustedProxyHops(db) != 4 {
		t.Fatalf("db hops")
	}
	if HoldMaxAge(db) != 120*time.Second {
		t.Fatalf("db hold: %s", HoldMaxAge(db))
	}
	if _, ok := HealthInterval(db); ok {
		t.Fatal("health should be disabled via DB")
	}
}

func TestAdminSettingsHTTP(t *testing.T) {
	db := testDB(t)
	db.Create(&data.User{ID: 1, Username: "admin", Email: "admin@example.com", PasswordHash: "x", Role: "admin", Status: 1})

	svc := &SettingsService{DB: db}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/system/settings", nil)
	rec := httptest.NewRecorder()
	svc.get(rec, req)
	if rec.Code != 200 {
		t.Fatalf("get status %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Code int `json:"code"`
		Data struct {
			Settings  Settings               `json:"settings"`
			Effective map[string]interface{} `json:"effective"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.Code != 200 {
		t.Fatalf("get decode: %v body=%s", err, rec.Body.String())
	}
	if env.Data.Effective == nil {
		t.Fatal("expected effective block")
	}
}
