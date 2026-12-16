package service

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/eventbus"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

func (s *SupportService) settingsResponse(r *http.Request, st Settings) map[string]interface{} {
	base := requestBase(s.DB, st, r)
	view := adminView(st)
	// Surface the unified system public URL so the support form does not diverge.
	if u := system.PublicBaseURL(s.DB); u != "" {
		view.PublicBaseURL = u
	} else if view.PublicBaseURL == "" {
		view.PublicBaseURL = base
	}
	out := map[string]interface{}{
		"settings":               view,
		"maskedValue":            MaskedSecret,
		"baseUrl":                base,
		"webhookUrl":             base + "/api/v1/support/telegram/webhook",
		"discordInteractionsUrl": base + "/api/v1/support/discord/interactions",
		"chatwootWebhookUrl":     base + "/api/v1/support/chatwoot/webhook",
		"smtp":                   s.notifier().mailSender() != nil,
		"systemSettingsPath":     "/admin/system",
	}
	if st.Chatwoot.DashboardKey != "" {
		// the Dashboard App URL embeds the key: only an admin ever sees it
		out["dashboardAppUrl"] = base + "/support/context?key=" + st.Chatwoot.DashboardKey
	}
	return out
}

func (s *SupportService) adminGetSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	response.WriteOK(w, s.settingsResponse(r, loadSettings(s.DB)))
}

func (s *SupportService) adminPutSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var in Settings
	if !decodeBody(w, r, &in) {
		return
	}
	old := loadSettings(s.DB)
	merged := mergeUpdate(old, in)
	merged.normalize()
	merged.applyDefaults()
	if err := merged.validate(); err != nil {
		fail(w, bizerr.ParamError, err.Error())
		return
	}
	// Proxy publicBaseUrl into system settings (single source of truth).
	pub := strings.TrimRight(strings.TrimSpace(in.PublicBaseURL), "/")
	if pub != "" {
		sys := system.Load(s.DB)
		if sys.PublicBaseURL != pub {
			sys.PublicBaseURL = pub
			if err := system.Save(s.DB, sys); err != nil {
				fail(w, bizerr.InternalError, "could not save system public URL")
				return
			}
			system.Invalidate()
		}
	}
	merged.PublicBaseURL = "" // stop dual-writing into support settings
	// the customer-360 key and the Telegram webhook secret are server-generated on demand
	if merged.Chatwoot.BaseURL != "" && merged.Chatwoot.DashboardKey == "" {
		merged.Chatwoot.DashboardKey = randomHex(24)
	}
	if merged.Telegram.BotToken != "" && merged.Telegram.WebhookSecret == "" {
		merged.Telegram.WebhookSecret = randomHex(24)
	}
	if err := saveSettings(s.DB, merged); err != nil {
		fail(w, bizerr.InternalError, "could not save settings")
		return
	}
	s.ensureDiscordGateway()
	response.WriteOK(w, s.settingsResponse(r, loadSettings(s.DB)))
}

// adminTelegramRegister verifies the bot token (getMe) and points the bot's webhook at this panel.
func (s *SupportService) adminTelegramRegister(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	st := loadSettings(s.DB)
	if st.Telegram.BotToken == "" {
		fail(w, bizerr.ParamError, "save a bot token first")
		return
	}
	base := requestBase(s.DB, st, r)
	if err := checkHTTPURL(base, true); err != nil {
		fail(w, bizerr.ParamError, "Telegram needs a public https:// address (set Public base URL): "+err.Error())
		return
	}
	n := s.notifier()
	var me struct {
		Username string `json:"username"`
	}
	if err := n.telegramCall(st.Telegram.BotToken, "getMe", []byte("{}"), &me); err != nil {
		fail(w, bizerr.ParamError, err.Error())
		return
	}
	if st.Telegram.WebhookSecret == "" {
		st.Telegram.WebhookSecret = randomHex(24)
	}
	hook := base + "/api/v1/support/telegram/webhook"
	payload, _ := json.Marshal(map[string]interface{}{
		"url": hook, "secret_token": st.Telegram.WebhookSecret,
		"allowed_updates": []string{"message"}, "drop_pending_updates": true,
	})
	if err := n.telegramCall(st.Telegram.BotToken, "setWebhook", payload, nil); err != nil {
		fail(w, bizerr.ParamError, err.Error())
		return
	}
	st.Telegram.BotUsername = me.Username
	if err := saveSettings(s.DB, st); err != nil {
		fail(w, bizerr.InternalError, "could not save settings")
		return
	}
	response.WriteOK(w, map[string]interface{}{"username": me.Username, "webhookUrl": hook})
}

// adminTest pushes a test event to the calling admin through the real pipeline.
func (s *SupportService) adminTest(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireAdmin(s.DB, w, r)
	if !ok {
		return
	}
	st := loadSettings(s.DB)
	if !st.Enabled {
		fail(w, bizerr.ParamError, "support notifications are disabled")
		return
	}
	attempts := s.notifier().Handle(eventbus.Event{Name: eventbus.Test, UserID: uid})
	if attempts == nil {
		attempts = []Attempt{}
	}
	response.WriteOK(w, map[string]interface{}{"attempts": attempts})
}

type notificationDTO struct {
	data.NotificationLog
	Username string `json:"username"`
}

func (s *SupportService) adminNotifications(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	qs := r.URL.Query()
	page, _ := strconv.Atoi(qs.Get("pageNum"))
	size, _ := strconv.Atoi(qs.Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	q := s.DB.Model(&data.NotificationLog{})
	if v := qs.Get("status"); v != "" {
		q = q.Where("status = ?", v)
	}
	if v := qs.Get("channel"); v != "" {
		q = q.Where("channel = ?", v)
	}
	var total int64
	q.Count(&total)
	var rows []data.NotificationLog
	q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows)
	ids := map[int64]bool{}
	for _, row := range rows {
		if row.UserID > 0 {
			ids[row.UserID] = true
		}
	}
	names := map[int64]string{}
	if len(ids) > 0 {
		list := make([]int64, 0, len(ids))
		for id := range ids {
			list = append(list, id)
		}
		var users []data.User
		s.DB.Select("id", "username").Where("id IN ?", list).Find(&users)
		for _, u := range users {
			names[u.ID] = u.Username
		}
	}
	out := make([]notificationDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, notificationDTO{NotificationLog: row, Username: names[row.UserID]})
	}
	response.WriteOK(w, map[string]interface{}{"list": out, "total": total})
}
