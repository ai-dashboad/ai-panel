package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/captcha"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mailer"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"golang.org/x/crypto/bcrypt"
)

// Environment variables of the auth-core feature group (see docs/AUTH.md).
const (
	EnvLoginMaxFails     = "AI_PANEL_LOGIN_MAX_FAILS"     // failures per account before lock (default 5)
	EnvLoginLockSeconds  = "AI_PANEL_LOGIN_LOCK_SECONDS"  // lock length and counting window (default 900)
	EnvLoginCaptchaAfter = "AI_PANEL_LOGIN_CAPTCHA_AFTER" // failures before the captcha is demanded (default 3)
	EnvLoginIPMaxFails   = "AI_PANEL_LOGIN_IP_MAX_FAILS"  // failures per client IP before lock (default 4x MAX_FAILS)
	EnvLoginIPRPM        = "AI_PANEL_LOGIN_IP_RPM"        // password/MFA/reset attempts per minute per IP (default 120)
	EnvTrustedProxyHops  = "AI_PANEL_TRUSTED_PROXY_HOPS"  // X-Forwarded-For entries appended by trusted proxies (default 1)
	EnvPublicURL         = "AI_PANEL_PUBLIC_URL"
)

const (
	maxBodyBytes     = 64 << 10
	minPasswordLen   = 6  // same rule as register
	maxPasswordBytes = 72 // bcrypt input limit
	mfaTokenTTL      = 5 * time.Minute
	mfaPurpose       = "mfa"
	resetTokenTTL    = 30 * time.Minute
	resetMaxPerHour  = 5 // reset mails per account per hour (excess is silently dropped)
)

// coreConfig is resolved from the environment once per UserService.
type coreConfig struct {
	MaxFails     int
	IPMaxFails   int
	Lock         time.Duration
	CaptchaAfter int
	IPRPM        int64
	ProxyHops    int
	PublicURL    string
}

func envPositive(name string, def int) int {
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

func loadCoreConfig() coreConfig {
	c := coreConfig{
		MaxFails:     envPositive(EnvLoginMaxFails, 5),
		CaptchaAfter: envPositive(EnvLoginCaptchaAfter, 3),
		IPRPM:        int64(envPositive(EnvLoginIPRPM, 120)),
		ProxyHops:    envPositive(EnvTrustedProxyHops, 1),
		PublicURL:    strings.TrimRight(strings.TrimSpace(os.Getenv(EnvPublicURL)), "/"),
	}
	c.Lock = time.Duration(envPositive(EnvLoginLockSeconds, 900)) * time.Second
	c.IPMaxFails = envPositive(EnvLoginIPMaxFails, c.MaxFails*4)
	return c
}

func applyLoginOverride(c coreConfig, ov system.LoginThrottleSettings) coreConfig {
	if ov.MaxFails > 0 {
		c.MaxFails = ov.MaxFails
	}
	if ov.LockSeconds > 0 {
		c.Lock = time.Duration(ov.LockSeconds) * time.Second
	}
	if ov.CaptchaAfter > 0 {
		c.CaptchaAfter = ov.CaptchaAfter
	}
	if ov.IPMaxFails > 0 {
		c.IPMaxFails = ov.IPMaxFails
	} else if ov.MaxFails > 0 {
		c.IPMaxFails = ov.MaxFails * 4
	}
	if ov.IPRPM > 0 {
		c.IPRPM = int64(ov.IPRPM)
	}
	return c
}

// coreRT is the resolved runtime (config + optional mail / captcha providers).
type coreRT struct {
	cfg  coreConfig
	mail mailer.Sender
	cap  captcha.Verifier
}

// rt resolves mail/captcha/login/public URL from DB (preferred) with env fallback.
// Re-resolved each call so console system-settings changes apply without restart.
func (s *UserService) rt() *coreRT {
	cfg := applyLoginOverride(loadCoreConfig(), system.LoginOverride(s.DB))
	if hops := system.TrustedProxyHops(s.DB); hops > 0 {
		cfg.ProxyHops = hops
	}
	if u := system.PublicBaseURL(s.DB); u != "" {
		cfg.PublicURL = u
	}
	mail := s.Mailer
	if mail == nil {
		mail = system.Mailer(s.DB)
	}
	cap := s.Captcha
	if cap == nil {
		cap = system.Captcha(s.DB)
	}
	s.rtv = coreRT{cfg: cfg, mail: mail, cap: cap}
	return &s.rtv
}

func (s *UserService) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *UserService) limiter() ratelimit.Limiter {
	if s.Limiter != nil {
		return s.Limiter
	}
	return ratelimit.Active()
}

// runAsync runs fn off the request path (mail delivery must not change response timing).
func (s *UserService) runAsync(fn func()) {
	if s.async != nil {
		s.async(fn)
		return
	}
	go fn()
}

// sendMail delivers a message in the background; failures are logged without addresses/bodies.
func (s *UserService) sendMail(m mailer.Message) {
	snd := s.rt().mail
	if snd == nil {
		return
	}
	s.runAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := snd.Send(ctx, m); err != nil {
			slog.Warn("auth_mail_failed", "err", err.Error())
		}
	})
}

// ---- small helpers shared by the auth-core handlers ----

// failData writes an application error carrying a data payload (HTTP 200 + code != 200).
func failData(w http.ResponseWriter, code int, msg string, data interface{}) {
	response.Write(w, http.StatusOK, response.R{Code: code, Message: msg, Data: data, Timestamp: time.Now().UnixMilli()})
}

func readJSON(w http.ResponseWriter, r *http.Request, v interface{}) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		response.WriteFail(w, 200, bizerr.ParamError, "Invalid body")
		return false
	}
	return true
}

func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// clientIP returns the caller's address. X-Forwarded-For / X-Real-IP are honoured ONLY when the
// TCP peer is a private/loopback address (i.e. our own reverse proxy); the entry that many hops
// from the right is used, because everything left of it is client-controlled and spoofable.
func (s *UserService) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	if peer != nil && (peer.IsLoopback() || peer.IsPrivate() || peer.IsLinkLocalUnicast()) {
		if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
			parts := strings.Split(xf, ",")
			i := len(parts) - s.rt().cfg.ProxyHops
			if i < 0 {
				i = 0
			}
			if ip := net.ParseIP(strings.TrimSpace(parts[i])); ip != nil {
				return ip.String()
			}
		} else if xr := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); xr != nil {
			return xr.String()
		}
	}
	if peer != nil {
		return peer.String()
	}
	return clipStr(host, 64)
}

func clipStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// guardRate applies the shared (Redis when configured) per-IP attempt limiter. It answers the
// request itself and returns false when the caller must stop.
func (s *UserService) guardRate(w http.ResponseWriter, r *http.Request, subjects ...ratelimit.Subject) bool {
	lease, den := s.limiter().Acquire(r.Context(), subjects, 0)
	if den != nil {
		if den.Reason == ratelimit.ReasonUnavailable {
			response.WriteFail(w, 200, bizerr.ServiceUnavailable, "Rate limiter unavailable")
			return false
		}
		s.writeTooMany(w, den.RetryAfter)
		return false
	}
	lease.Release()
	return true
}

func (s *UserService) writeTooMany(w http.ResponseWriter, d time.Duration) {
	secs := int((d + time.Second - 1) / time.Second)
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	failData(w, bizerr.TooManyRequests, "Too many attempts", map[string]interface{}{"retryAfter": secs})
}

// publicURL is the external base URL, "" when unset. It is the only source for links in e-mail:
// the Host header is never used (password-reset poisoning).
func (s *UserService) publicURL() string { return s.rt().cfg.PublicURL }

// ---- account lookup / timing equalisation ----

var (
	dummyOnce sync.Once
	dummyHash string
)

// dummyBcryptHash is a valid bcrypt hash (same cost as real accounts) of a random value, used so an
// unknown account costs the same single bcrypt comparison as a wrong password.
func dummyBcryptHash() string {
	dummyOnce.Do(func() {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		h, err := bcrypt.GenerateFromPassword(b, bcrypt.DefaultCost)
		if err != nil {
			h = []byte("$2a$10$7EqJtq98hPqEX7fNZaFWoOhi5BUyN4ZZ5v9MpJk2kXJ0kZ2n9nF6W")
		}
		dummyHash = string(h)
	})
	return dummyHash
}

// findUserByIdent resolves a typed username or e-mail: exact match first (the historical
// behaviour), then a case-insensitive match that is accepted only when it is unambiguous.
func (s *UserService) findUserByIdent(ident string) (data.User, bool) {
	var u data.User
	if err := s.DB.Where("username = ? OR email = ?", ident, ident).Limit(1).Find(&u).Error; err == nil && u.ID != 0 {
		return u, true
	}
	l := strings.ToLower(ident)
	var us []data.User
	if err := s.DB.Where("LOWER(username) = ? OR LOWER(email) = ?", l, l).Limit(2).Find(&us).Error; err == nil && len(us) == 1 {
		return us[0], true
	}
	return data.User{}, false
}

func (s *UserService) totpEnabled(uid int64) bool {
	var n int64
	if err := s.DB.Model(&data.UserTOTP{}).Where("user_id = ? AND enabled = ?", uid, true).Count(&n).Error; err != nil {
		return false
	}
	return n > 0
}
