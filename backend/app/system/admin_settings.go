package system

import (
	"context"
	"encoding/json"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/demo"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mailer"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/oauthx"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

// SettingsService exposes admin CRUD for operator system settings.
type SettingsService struct {
	DB *gorm.DB
}

func (s *SettingsService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/system/settings", mw.AdminOnly(s.DB, s.get))
	mux.HandleFunc("PUT /api/v1/admin/system/settings", mw.AdminOnly(s.DB, s.put))
	mux.HandleFunc("POST /api/v1/admin/system/settings/smtp/test", mw.AdminOnly(s.DB, s.testSMTP))
	InitSecrets(s.DB)
}

func (s *SettingsService) get(w http.ResponseWriter, r *http.Request) {
	if demo.Enabled() {
		response.WriteOK(w, map[string]interface{}{"masked": true})
		return
	}
	stored := Load(s.DB)
	view := adminView(stored)
	rl := RateLimitConfig(s.DB)
	hiv, hok := HealthInterval(s.DB)
	response.WriteOK(w, map[string]interface{}{
		"settings": view,
		"effective": map[string]interface{}{
			"publicBaseUrl":       PublicBaseURL(s.DB),
			"smtpConfigured":      Mailer(s.DB) != nil,
			"turnstileConfigured": Captcha(s.DB) != nil,
			"oauth":               oauthConfiguredIDs(s.DB),
			"loginDefaults": map[string]int{
				"maxFails":     EnvIntHint("AI_PANEL_LOGIN_MAX_FAILS", 5),
				"lockSeconds":  EnvIntHint("AI_PANEL_LOGIN_LOCK_SECONDS", 900),
				"captchaAfter": EnvIntHint("AI_PANEL_LOGIN_CAPTCHA_AFTER", 3),
				"ipMaxFails":   EnvIntHint("AI_PANEL_LOGIN_IP_MAX_FAILS", EnvIntHint("AI_PANEL_LOGIN_MAX_FAILS", 5)*4),
				"ipRpm":        EnvIntHint("AI_PANEL_LOGIN_IP_RPM", 120),
			},
			"limitsDefaults": LimitsDefaultsHint(),
			"limits": map[string]int64{
				"defaultRpm":         rl.KeyDefault.RPM,
				"defaultTpm":         rl.KeyDefault.TPM,
				"defaultConcurrency": rl.KeyDefault.MaxConcurrent,
				"userRpm":            rl.User.RPM,
				"userTpm":            rl.User.TPM,
				"userConcurrency":    rl.User.MaxConcurrent,
				"defaultMaxTokens":   DefaultMaxTokens(s.DB),
			},
			"runtimeDefaults": RuntimeDefaultsHint(),
			"runtime": map[string]interface{}{
				"trustedProxyHops":       TrustedProxyHops(s.DB),
				"holdMaxAgeSec":          int(HoldMaxAge(s.DB) / time.Second),
				"holdJanitorIntervalSec": int(HoldJanitorInterval(s.DB) / time.Second),
				"healthIntervalSec":      int(hiv / time.Second),
				"healthEnabled":          hok,
			},
			"source": map[string]string{
				"publicBaseUrl": publicURLSource(s.DB),
				"smtp":          smtpSource(s.DB),
			},
		},
	})
}

func oauthConfiguredIDs(db *gorm.DB) []string {
	ids := oauthx.SortedIDs(OAuthProviders(db))
	if ids == nil {
		return []string{}
	}
	return ids
}

func publicURLSource(db *gorm.DB) string {
	if u := strings.TrimSpace(Effective(db).PublicBaseURL); u != "" {
		return "db"
	}
	if strings.TrimSpace(os.Getenv("AI_PANEL_PUBLIC_URL")) != "" {
		return "env"
	}
	return "none"
}

func smtpSource(db *gorm.DB) string {
	s := Effective(db).SMTP
	if strings.TrimSpace(s.Host) != "" && strings.TrimSpace(s.From) != "" {
		return "db"
	}
	if mailer.FromEnv() != nil {
		return "env"
	}
	return "none"
}

func (s *SettingsService) put(w http.ResponseWriter, r *http.Request) {
	if demo.Enabled() {
		response.WriteFail(w, 200, bizerr.Forbidden, "Settings are read-only in demo mode")
		return
	}
	var body struct {
		Settings Settings `json:"settings"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "invalid body")
		return
	}
	in := body.Settings
	in.PublicBaseURL = strings.TrimRight(strings.TrimSpace(in.PublicBaseURL), "/")
	if in.PublicBaseURL != "" {
		if !strings.HasPrefix(in.PublicBaseURL, "https://") && !strings.HasPrefix(in.PublicBaseURL, "http://") {
			response.WriteFail(w, 200, bizerr.ParamError, "publicBaseUrl must be an http(s) URL")
			return
		}
	}
	if tls := strings.ToLower(strings.TrimSpace(in.SMTP.TLS)); tls != "" {
		switch tls {
		case mailer.TLSStartTLS, mailer.TLSImplicit, mailer.TLSNone:
			in.SMTP.TLS = tls
		default:
			response.WriteFail(w, 200, bizerr.ParamError, "smtp.tls must be starttls, tls, or none")
			return
		}
	}
	old := Load(s.DB)
	merged := mergeUpdate(old, in)
	if err := Save(s.DB, merged); err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "save failed")
		return
	}
	Invalidate()
	response.WriteOK(w, map[string]interface{}{
		"settings": adminView(Load(s.DB)),
	})
}

type smtpTestReq struct {
	To string `json:"to"`
}

func (s *SettingsService) testSMTP(w http.ResponseWriter, r *http.Request) {
	if demo.Enabled() {
		response.WriteFail(w, 200, bizerr.Forbidden, "Unavailable in demo mode")
		return
	}
	var req smtpTestReq
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req)
	to := strings.TrimSpace(req.To)
	if to == "" {
		if uid, ok := mw.UserID(r.Context()); ok {
			var email string
			_ = s.DB.Table("t_user").Select("email").Where("id = ?", uid).Scan(&email).Error
			to = strings.TrimSpace(email)
		}
	}
	if _, err := mail.ParseAddress(to); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "valid recipient email required")
		return
	}
	snd := Mailer(s.DB)
	if snd == nil {
		response.WriteFail(w, 200, bizerr.ServiceUnavailable, "SMTP is not configured")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	err := snd.Send(ctx, mailer.Message{
		To:      to,
		Subject: "AI Panel SMTP test",
		Body:    "This is a test message from AI Panel system settings.\nIf you received it, outgoing mail is working.\n",
	})
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "send failed: "+err.Error())
		return
	}
	response.WriteOK(w, map[string]interface{}{"ok": true, "to": to})
}
