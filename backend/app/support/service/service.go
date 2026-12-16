// Package service implements customer communication (docs/SUPPORT.md): Chatwoot widget identity
// and contact sync, the customer-360 context endpoint, Telegram binding + bot webhook, and the
// notification pipeline fed by pkg/eventbus.
package service

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

// SupportService exposes the support routes.
type SupportService struct {
	DB *gorm.DB
	// Notifier delivers events; nil = a default one on DB.
	Notifier *Notifier
	// DisableSubscribe skips wiring the notifier to the event bus (tests).
	DisableSubscribe bool

	once   sync.Once
	syncMu sync.Mutex
	syncAt map[int64]time.Time // last Chatwoot sync per user (throttle)
	ctxLim *failLimiter

	gwMu      sync.Mutex
	discordGW *discordGateway
}

func (s *SupportService) notifier() *Notifier {
	if s.Notifier == nil {
		s.Notifier = &Notifier{DB: s.DB}
	}
	return s.Notifier
}

// RegisterRoutes mounts every support route and (once) subscribes the notifier to the bus.
func (s *SupportService) RegisterRoutes(mux *http.ServeMux) {
	s.ctxLim = newFailLimiter(30, time.Minute)
	s.syncAt = map[int64]time.Time{}

	// signed-in users
	mux.HandleFunc("GET /api/v1/support/widget", mw.UserOnly(s.widget))
	mux.HandleFunc("GET /api/v1/support/preferences", mw.UserOnly(s.getPreferences))
	mux.HandleFunc("PUT /api/v1/support/preferences", mw.UserOnly(s.putPreferences))
	mux.HandleFunc("POST /api/v1/support/bind/start", mw.UserOnly(s.bindStart))
	mux.HandleFunc("POST /api/v1/support/bind/discord-oauth", mw.UserOnly(s.bindDiscordOAuth))
	mux.HandleFunc("DELETE /api/v1/support/bindings/{channel}", mw.UserOnly(s.unbind))

	// authenticated by a shared secret, not a JWT (see each handler)
	mux.HandleFunc("POST /api/v1/support/telegram/webhook", s.telegramWebhook)
	mux.HandleFunc("POST /api/v1/support/discord/interactions", s.discordInteractions)
	mux.HandleFunc("POST /api/v1/support/chatwoot/webhook", s.chatwootWebhook)
	mux.HandleFunc("GET /api/v1/support/context", s.context)

	// admin
	mux.HandleFunc("GET /api/v1/admin/support/settings", s.adminGetSettings)
	mux.HandleFunc("PUT /api/v1/admin/support/settings", s.adminPutSettings)
	mux.HandleFunc("POST /api/v1/admin/support/telegram/register", s.adminTelegramRegister)
	mux.HandleFunc("POST /api/v1/admin/support/test", s.adminTest)
	mux.HandleFunc("GET /api/v1/admin/support/notifications", s.adminNotifications)

	InitSecrets(s.DB)
	if !s.DisableSubscribe {
		s.once.Do(func() { s.notifier().Subscribe() })
	}
	s.ensureDiscordGateway()
}

func fail(w http.ResponseWriter, code int, msg string) { response.WriteFail(w, 200, code, msg) }

func decodeBody(w http.ResponseWriter, r *http.Request, v interface{}) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		fail(w, bizerr.ParamError, "invalid body")
		return false
	}
	return true
}

// publicBaseFor resolves the externally reachable origin for links in messages:
// system settings (DB then AI_PANEL_PUBLIC_URL), then legacy support/payment fields, then env.
// "" when none is known.
func publicBaseFor(db *gorm.DB, st Settings) string {
	if u := system.PublicBaseURL(db); u != "" {
		return u
	}
	if u := strings.TrimRight(strings.TrimSpace(st.PublicBaseURL), "/"); u != "" {
		return u
	}
	var row data.PaymentSetting
	if db.Where("setting_key = ?", "global").Limit(1).Find(&row).Error == nil && row.ID != 0 {
		var g struct {
			PublicBaseURL string `json:"publicBaseUrl"`
		}
		if json.Unmarshal([]byte(row.Value), &g) == nil {
			if u := strings.TrimRight(strings.TrimSpace(g.PublicBaseURL), "/"); u != "" {
				return u
			}
		}
	}
	for _, k := range []string{"PUBLIC_BASE_URL", "PAYMENT_PUBLIC_BASE_URL"} {
		if u := strings.TrimRight(strings.TrimSpace(os.Getenv(k)), "/"); u != "" {
			return u
		}
	}
	return ""
}

// requestBase is publicBaseFor with a fallback to the incoming request's origin.
func requestBase(db *gorm.DB, st Settings, r *http.Request) string {
	if u := publicBaseFor(db, st); u != "" {
		return u
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	return scheme + "://" + host
}

// failLimiter is a tiny fixed-window per-key counter used on the key-gated public endpoints.
type failLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func newFailLimiter(max int, window time.Duration) *failLimiter {
	return &failLimiter{max: max, window: window, hits: map[string][]time.Time{}}
}

// allow records a hit for key and reports whether it is within the limit.
func (l *failLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cut := now.Add(-l.window)
	h := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cut) {
			h = append(h, t)
		}
	}
	if len(h) >= l.max {
		l.hits[key] = h
		return false
	}
	l.hits[key] = append(h, now)
	if len(l.hits) > 5000 { // bound memory under address spraying
		for k, v := range l.hits {
			if len(v) == 0 || v[len(v)-1].Before(cut) {
				delete(l.hits, k)
			}
		}
	}
	return true
}

func clientIP(r *http.Request) string {
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		if i := strings.IndexByte(xf, ','); i >= 0 {
			xf = xf[:i]
		}
		return strings.TrimSpace(xf)
	}
	host := r.RemoteAddr
	if i := strings.LastIndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	return host
}
