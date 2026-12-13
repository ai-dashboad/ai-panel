package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/eventbus"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mailer"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var dbSeq atomic.Int64

func newDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:support_test_%d?mode=memory&cache=shared", dbSeq.Add(1))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(data.AllModels()...); err != nil {
		t.Fatal(err)
	}
	db.Create(&data.User{ID: 1, Username: "alice", Email: "alice@x.io", PasswordHash: "x", Role: "employee", Language: "zh-CN"})
	db.Create(&data.User{ID: 2, Username: "bob", Email: "bob@x.io", PasswordHash: "x", Role: "employee", Language: "en"})
	db.Create(&data.User{ID: 9, Username: "root", Email: "root@x.io", PasswordHash: "x", Role: "admin"})
	db.Create(&data.BillingAccount{UserID: 1, Balance: 12.5, BillingRate: 1})
	return db
}

// fakeTelegram records Bot API calls and can be told to fail sendMessage.
type fakeTelegram struct {
	srv      *httptest.Server
	mu       sync.Mutex
	sent     []map[string]interface{}
	hooks    []map[string]interface{}
	failSend bool
	tokens   []string
}

func newFakeTelegram(t *testing.T) *fakeTelegram {
	f := &fakeTelegram{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/bot"), "/")
		f.tokens = append(f.tokens, parts[0])
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch parts[len(parts)-1] {
		case "getMe":
			io.WriteString(w, `{"ok":true,"result":{"username":"panel_bot"}}`)
		case "setWebhook":
			f.hooks = append(f.hooks, body)
			io.WriteString(w, `{"ok":true,"result":true}`)
		case "sendMessage":
			if f.failSend {
				w.WriteHeader(403)
				io.WriteString(w, `{"ok":false,"description":"Forbidden: bot was blocked by the user"}`)
				return
			}
			f.sent = append(f.sent, body)
			io.WriteString(w, `{"ok":true,"result":{}}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeTelegram) messages() []map[string]interface{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]interface{}(nil), f.sent...)
}

type fakeMail struct {
	mu   sync.Mutex
	sent []mailer.Message
}

func (m *fakeMail) Send(_ context.Context, msg mailer.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, msg)
	return nil
}

type rig struct {
	t    *testing.T
	db   *gorm.DB
	svc  *SupportService
	mux  *http.ServeMux
	tg   *fakeTelegram
	mail *fakeMail
}

func newRig(t *testing.T) *rig {
	t.Helper()
	eventbus.Reset()
	t.Cleanup(eventbus.Reset)
	db := newDB(t)
	tg := newFakeTelegram(t)
	mail := &fakeMail{}
	svc := &SupportService{DB: db, DisableSubscribe: true, Notifier: &Notifier{DB: db, TelegramAPI: tg.srv.URL, Mail: mail}}
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)
	return &rig{t: t, db: db, svc: svc, mux: mux, tg: tg, mail: mail}
}

func (r *rig) configure(mut func(*Settings)) Settings {
	r.t.Helper()
	st := loadSettings(r.db)
	st.Enabled = true
	st.Telegram = Telegram{Enabled: true, BotToken: "123:SECRET-BOT-TOKEN", BotUsername: "panel_bot", WebhookSecret: "whsecret"}
	st.Email.Enabled = true
	st.PublicBaseURL = "https://panel.example.com"
	if mut != nil {
		mut(&st)
	}
	if err := saveSettings(r.db, st); err != nil {
		r.t.Fatal(err)
	}
	return st
}

type envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"message"`
	Data json.RawMessage `json:"data"`
}

func (r *rig) call(method, path string, body interface{}, uid int64, role string) (envelope, *httptest.ResponseRecorder) {
	r.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	if uid > 0 {
		ctx := context.WithValue(req.Context(), mw.CtxUserID, uid)
		if role != "" {
			ctx = context.WithValue(ctx, mw.CtxRole, role)
		}
		req = req.WithContext(ctx)
	}
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, req)
	var env envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return env, rec
}

func decode(t *testing.T, raw json.RawMessage, v interface{}) {
	t.Helper()
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
}

// ---- settings ----

func TestSettingsAreAdminOnlyMaskedAndEncrypted(t *testing.T) {
	t.Setenv("AI_PANEL_SECRET_KEY", "unit-test-key-material")
	r := newRig(t)

	if env, _ := r.call("GET", "/api/v1/admin/support/settings", nil, 1, "employee"); env.Code == 200 {
		t.Fatal("non-admin must not read settings")
	}
	in := map[string]interface{}{
		"enabled":  true,
		"chatwoot": map[string]string{"baseUrl": "https://chat.example.com/", "accountId": "1", "apiToken": "api-tok", "websiteToken": "web-tok", "identityKey": "idkey"},
		"telegram": map[string]interface{}{"enabled": true, "botToken": "999:BOT"},
		"webhook":  map[string]interface{}{"enabled": true, "url": "https://hooks.example.com/x", "secret": "whs"},
		"channels": []string{"telegram", "email"},
	}
	env, rec := r.call("PUT", "/api/v1/admin/support/settings", in, 9, "admin")
	if env.Code != 200 {
		t.Fatalf("put: %s", rec.Body.String())
	}
	body := rec.Body.String()
	for _, secret := range []string{"api-tok", "idkey", "999:BOT", `"whs"`} {
		if strings.Contains(body, secret) {
			t.Fatalf("secret %q leaked in admin response: %s", secret, body)
		}
	}
	var view struct {
		Settings        Settings `json:"settings"`
		DashboardAppURL string   `json:"dashboardAppUrl"`
	}
	decode(t, env.Data, &view)
	if view.Settings.Chatwoot.BaseURL != "https://chat.example.com" {
		t.Fatalf("base url not normalised: %q", view.Settings.Chatwoot.BaseURL)
	}
	if view.Settings.Chatwoot.APIToken != MaskedSecret || view.Settings.Chatwoot.DashboardKey != MaskedSecret {
		t.Fatalf("secrets must be masked: %+v", view.Settings.Chatwoot)
	}
	if !strings.Contains(view.DashboardAppURL, "/support/context?key=") {
		t.Fatalf("dashboard app url: %q", view.DashboardAppURL)
	}

	// at rest: sealed, and the generated webhook secret exists
	var row data.SupportSetting
	r.db.Where("setting_key = ?", "global").First(&row)
	for _, secret := range []string{"api-tok", "idkey", "999:BOT", "whs"} {
		if strings.Contains(row.Value, `"`+secret+`"`) {
			t.Fatalf("plaintext secret %q stored: %s", secret, row.Value)
		}
	}
	st := loadSettings(r.db)
	if st.Chatwoot.APIToken != "api-tok" || st.Telegram.BotToken != "999:BOT" || st.Telegram.WebhookSecret == "" || st.Chatwoot.DashboardKey == "" {
		t.Fatalf("round trip: %+v", st)
	}

	// sending the masked values back keeps them; the server-managed webhook secret cannot be chosen
	keep := Settings{Enabled: true, Chatwoot: Chatwoot{BaseURL: "https://chat.example.com", APIToken: MaskedSecret, IdentityKey: MaskedSecret, DashboardKey: MaskedSecret, WebsiteToken: "web-tok", AccountID: "1"},
		Telegram: Telegram{Enabled: true, BotToken: MaskedSecret, WebhookSecret: "attacker-chosen"}, Webhook: Webhook{Secret: MaskedSecret}}
	if env, rec := r.call("PUT", "/api/v1/admin/support/settings", keep, 9, "admin"); env.Code != 200 {
		t.Fatalf("keep: %s", rec.Body.String())
	}
	st2 := loadSettings(r.db)
	if st2.Chatwoot.APIToken != "api-tok" || st2.Telegram.WebhookSecret != st.Telegram.WebhookSecret || st2.Chatwoot.DashboardKey != st.Chatwoot.DashboardKey {
		t.Fatalf("masked update changed secrets: %+v", st2)
	}
}

func TestSettingsValidation(t *testing.T) {
	r := newRig(t)
	bad := []Settings{
		{Chatwoot: Chatwoot{BaseURL: "ftp://x"}},
		{Webhook: Webhook{URL: "javascript:alert(1)"}},
		{Webhook: Webhook{URL: "https://user:pw@h.example.com"}},
		{Channels: []string{"telegram", "pigeon"}},
		{Channels: []string{"email", "email"}},
	}
	for i, in := range bad {
		if env, _ := r.call("PUT", "/api/v1/admin/support/settings", in, 9, "admin"); env.Code != 400 {
			t.Errorf("case %d accepted: %+v", i, env)
		}
	}
}

// ---- widget ----

func TestWidgetIdentityIsSignedAndOptional(t *testing.T) {
	r := newRig(t)
	if env, _ := r.call("GET", "/api/v1/support/widget", nil, 0, ""); env.Code == 200 {
		t.Fatal("widget needs a signed-in user")
	}
	var off struct{ Enabled bool }
	env, _ := r.call("GET", "/api/v1/support/widget", nil, 1, "employee")
	decode(t, env.Data, &off)
	if off.Enabled {
		t.Fatal("must be disabled before configuration")
	}

	r.configure(func(s *Settings) {
		s.Chatwoot = Chatwoot{BaseURL: "https://chat.example.com", WebsiteToken: "web-tok"}
	})
	var anon map[string]interface{}
	env, _ = r.call("GET", "/api/v1/support/widget", nil, 1, "employee")
	decode(t, env.Data, &anon)
	if anon["enabled"] != true || anon["identifier"] != nil || anon["identifierHash"] != nil {
		t.Fatalf("without an identity key the visitor must stay anonymous: %v", anon)
	}

	r.configure(func(s *Settings) {
		s.Chatwoot = Chatwoot{BaseURL: "https://chat.example.com", WebsiteToken: "web-tok", IdentityKey: "k"}
	})
	var got map[string]interface{}
	env, _ = r.call("GET", "/api/v1/support/widget", nil, 1, "employee")
	decode(t, env.Data, &got)
	if got["identifier"] != "u1" || got["identifierHash"] != identityHash("k", "u1") || got["email"] != "alice@x.io" || got["locale"] != "zh-CN" {
		t.Fatalf("widget payload: %v", got)
	}
	if identityHash("k", "u1") == identityHash("k", "u2") {
		t.Fatal("hash must depend on the identifier")
	}
}

// ---- binding via the Telegram bot ----

func tgUpdateBody(chat int64, text string) string {
	return fmt.Sprintf(`{"update_id":1,"message":{"from":{"id":%d,"is_bot":false,"username":"tguser","language_code":"zh"},"chat":{"id":%d,"type":"private"},"text":%q}}`, chat, chat, text)
}

func (r *rig) webhook(secret, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/v1/support/telegram/webhook", strings.NewReader(body))
	if secret != "" {
		req.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
	}
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, req)
	return rec
}

func (r *rig) startBind(uid int64) string {
	r.t.Helper()
	env, rec := r.call("POST", "/api/v1/support/bind/start", map[string]string{"channel": "telegram"}, uid, "employee")
	if env.Code != 200 {
		r.t.Fatalf("bind start: %s", rec.Body.String())
	}
	var out struct {
		Code     string `json:"code"`
		DeepLink string `json:"deepLink"`
	}
	decode(r.t, env.Data, &out)
	if !strings.HasPrefix(out.DeepLink, "https://t.me/panel_bot?start=") || !strings.HasSuffix(out.DeepLink, out.Code) {
		r.t.Fatalf("deep link: %q", out.DeepLink)
	}
	return out.Code
}

func TestTelegramBindingFlow(t *testing.T) {
	r := newRig(t)
	r.configure(nil)

	// the webhook only answers to Telegram
	for _, secret := range []string{"", "wrong"} {
		if rec := r.webhook(secret, tgUpdateBody(100, "/start x")); rec.Code != http.StatusForbidden {
			t.Fatalf("secret %q: %d", secret, rec.Code)
		}
	}

	// codes need a signed-in user, and the bot must be configured
	if env, _ := r.call("POST", "/api/v1/support/bind/start", map[string]string{"channel": "telegram"}, 0, ""); env.Code == 200 {
		t.Fatal("anonymous bind start accepted")
	}

	code := r.startBind(1)
	var raw data.ContactBindCode
	r.db.First(&raw)
	if raw.CodeHash == code || strings.Contains(raw.CodeHash, code) {
		t.Fatal("bind code must be stored hashed")
	}

	if rec := r.webhook("whsecret", tgUpdateBody(100, "/start "+code)); rec.Code != 200 {
		t.Fatalf("webhook: %d", rec.Code)
	}
	var id data.ContactIdentity
	r.db.Where("user_id = ?", 1).First(&id)
	if id.ExternalID != "100" || id.Channel != "telegram" || !id.OptIn || id.Handle != "tguser" || id.Locale != "zh-CN" {
		t.Fatalf("identity: %+v", id)
	}
	msgs := r.tg.messages()
	if len(msgs) != 1 || !strings.Contains(msgs[0]["text"].(string), "绑定成功") {
		t.Fatalf("bot reply (should be Chinese): %v", msgs)
	}

	// single use
	r.webhook("whsecret", tgUpdateBody(100, "/start "+code))
	if got := r.tg.messages(); !strings.Contains(got[len(got)-1]["text"].(string), "无效或已过期") {
		t.Fatalf("reused code reply: %v", got[len(got)-1])
	}

	// the same chat cannot be claimed by a second account
	code2 := r.startBind(2)
	r.webhook("whsecret", tgUpdateBody(100, "/start "+code2))
	var n int64
	r.db.Model(&data.ContactIdentity{}).Where("channel = ? AND external_id = ?", "telegram", "100").Count(&n)
	var owner data.ContactIdentity
	r.db.Where("external_id = ?", "100").First(&owner)
	if n != 1 || owner.UserID != 1 {
		t.Fatalf("chat hijacked: n=%d owner=%d", n, owner.UserID)
	}
	var unused data.ContactBindCode
	r.db.Where("user_id = ?", 2).First(&unused)
	if unused.UsedAt != nil {
		t.Fatal("a refused code must not be burned")
	}

	// expired codes are rejected
	code3 := r.startBind(2)
	r.db.Model(&data.ContactBindCode{}).Where("user_id = ?", 2).Update("expires_at", time.Now().Add(-time.Minute))
	before := len(r.tg.messages())
	r.webhook("whsecret", tgUpdateBody(200, "/start "+code3))
	if r.db.Model(&data.ContactIdentity{}).Where("user_id = ?", 2).Count(&n); n != 0 {
		t.Fatal("expired code bound a chat")
	}
	if len(r.tg.messages()) != before+1 {
		t.Fatal("expected an error reply")
	}

	// /stop and /resume
	r.webhook("whsecret", tgUpdateBody(100, "/stop"))
	r.db.Where("user_id = ?", 1).First(&id)
	if id.OptIn {
		t.Fatal("/stop must opt out")
	}
	r.webhook("whsecret", tgUpdateBody(100, "/resume"))
	r.db.Where("user_id = ?", 1).First(&id)
	if !id.OptIn {
		t.Fatal("/resume must opt in")
	}
	// strangers get help, no data
	r.webhook("whsecret", tgUpdateBody(555, "/stop"))
	if got := r.tg.messages(); !strings.Contains(got[len(got)-1]["text"].(string), "尚未绑定") {
		t.Fatalf("stranger reply: %v", got[len(got)-1])
	}
	// groups and bots are ignored
	cnt := len(r.tg.messages())
	r.webhook("whsecret", `{"message":{"from":{"id":1,"is_bot":true},"chat":{"id":1,"type":"private"},"text":"/start"}}`)
	r.webhook("whsecret", `{"message":{"from":{"id":1,"is_bot":false},"chat":{"id":-5,"type":"group"},"text":"/start"}}`)
	if len(r.tg.messages()) != cnt {
		t.Fatal("bots and group chats must be ignored")
	}

	// unbinding through the API
	env, _ := r.call("DELETE", "/api/v1/support/bindings/telegram", nil, 1, "employee")
	r.db.Model(&data.ContactIdentity{}).Where("user_id = ?", 1).Count(&n)
	if env.Code != 200 || n != 0 {
		t.Fatalf("unbind: %+v n=%d", env, n)
	}
}

func TestBindCodeSupersedesAndNeedsConfiguredBot(t *testing.T) {
	r := newRig(t)
	if env, _ := r.call("POST", "/api/v1/support/bind/start", map[string]string{"channel": "telegram"}, 1, "employee"); env.Code == 200 {
		t.Fatal("must fail while Telegram is not configured")
	}
	r.configure(nil)
	first := r.startBind(1)
	second := r.startBind(1)
	r.webhook("whsecret", tgUpdateBody(100, "/start "+first))
	var n int64
	if r.db.Model(&data.ContactIdentity{}).Count(&n); n != 0 {
		t.Fatal("a superseded code must not work")
	}
	r.webhook("whsecret", tgUpdateBody(100, "/start "+second))
	if r.db.Model(&data.ContactIdentity{}).Count(&n); n != 1 {
		t.Fatal("latest code must work")
	}
	if env, _ := r.call("POST", "/api/v1/support/bind/start", map[string]string{"channel": "pigeon"}, 1, "employee"); env.Code == 200 {
		t.Fatal("unknown channel accepted")
	}
}

// ---- notifications ----

func (r *rig) bindTelegram(uid int64, chat string, optIn bool) {
	r.db.Create(&data.ContactIdentity{UserID: uid, Channel: "telegram", ExternalID: chat, OptIn: optIn, VerifiedAt: time.Now()})
	if !optIn {
		r.db.Model(&data.ContactIdentity{}).Where("user_id = ?", uid).Update("opt_in", false)
	}
}

func TestNotifyPrefersTelegramThenFallsBackToEmail(t *testing.T) {
	r := newRig(t)
	r.configure(nil)
	n := r.svc.notifier()
	ev := eventbus.Event{Name: eventbus.TopupSuccess, UserID: 1, Vars: map[string]string{"amount": "20.00", "orderNo": "P1"}}

	// no telegram yet: email (Chinese user)
	att := n.Handle(ev)
	if len(att) != 1 || att[0].Channel != "email" || att[0].Status != "sent" {
		t.Fatalf("attempts: %+v", att)
	}
	if len(r.mail.sent) != 1 || r.mail.sent[0].To != "alice@x.io" || !strings.Contains(r.mail.sent[0].Body, "$20.00") || !strings.Contains(r.mail.sent[0].Body, "$12.50") {
		t.Fatalf("mail: %+v", r.mail.sent)
	}
	if !strings.Contains(r.mail.sent[0].Subject, "充值到账") {
		t.Fatalf("subject should be localised: %q", r.mail.sent[0].Subject)
	}

	// telegram bound: telegram wins, no email
	r.bindTelegram(1, "100", true)
	att = n.Handle(ev)
	if len(att) != 1 || att[0].Channel != "telegram" || att[0].Status != "sent" || len(r.mail.sent) != 1 {
		t.Fatalf("attempts: %+v mails=%d", att, len(r.mail.sent))
	}
	if m := r.tg.messages(); len(m) != 1 || m[0]["chat_id"] != "100" || !strings.Contains(m[0]["text"].(string), "$20.00") {
		t.Fatalf("telegram: %v", m)
	}

	// telegram failing (user blocked the bot): logged, then email takes over; the token never shows
	r.tg.failSend = true
	att = n.Handle(ev)
	if len(att) != 2 || att[0].Status != "failed" || att[1].Channel != "email" || att[1].Status != "sent" {
		t.Fatalf("fallback: %+v", att)
	}
	if strings.Contains(att[0].Error, "SECRET-BOT-TOKEN") {
		t.Fatalf("bot token leaked: %q", att[0].Error)
	}
	var logs int64
	r.db.Model(&data.NotificationLog{}).Where("status = ?", "failed").Count(&logs)
	if logs != 1 {
		t.Fatalf("failed attempt must be logged, got %d", logs)
	}
	r.tg.failSend = false

	// /stop (opt-out) on telegram: skipped silently, email used
	r.db.Model(&data.ContactIdentity{}).Where("user_id = ?", 1).Update("opt_in", false)
	att = n.Handle(ev)
	if len(att) != 1 || att[0].Channel != "email" {
		t.Fatalf("opt-out: %+v", att)
	}
}

func TestNotifyRespectsDisabledSwitchesAndPrefs(t *testing.T) {
	r := newRig(t)
	n := r.svc.notifier()
	ev := eventbus.Event{Name: eventbus.TopupSuccess, UserID: 1, Vars: map[string]string{"amount": "5"}}

	if att := n.Handle(ev); att != nil || len(r.mail.sent) != 0 { // feature disabled
		t.Fatalf("disabled feature delivered: %+v", att)
	}
	r.configure(nil)
	r.db.Create(&data.NotificationPref{UserID: 1, Event: "topup_success", Enabled: false})
	if att := n.Handle(ev); len(att) != 0 || len(r.mail.sent) != 0 {
		t.Fatalf("user opted out of the event: %+v", att)
	}
	// the opt-out is per event
	if att := n.Handle(eventbus.Event{Name: eventbus.BalanceLow, UserID: 1}); len(att) != 1 {
		t.Fatalf("other events still flow: %+v", att)
	}
	// channel switched off
	r.configure(func(s *Settings) { s.Email.Enabled = false })
	if att := n.Handle(eventbus.Event{Name: eventbus.BalanceLow, UserID: 1}); len(att) != 0 {
		t.Fatalf("email disabled: %+v", att)
	}
	// unknown user / unknown event
	if att := n.Handle(eventbus.Event{Name: eventbus.TopupSuccess, UserID: 404}); att != nil {
		t.Fatalf("unknown user: %+v", att)
	}
}

func TestNotifyDedupe(t *testing.T) {
	r := newRig(t)
	r.configure(nil)
	n := r.svc.notifier()
	clock := time.Now()
	n.Now = func() time.Time { return clock }
	ev := eventbus.Event{Name: eventbus.BalanceLow, UserID: 1, DedupKey: "balance_low:1", DedupWindow: 24 * time.Hour}

	if att := n.Handle(ev); len(att) != 1 {
		t.Fatalf("first: %+v", att)
	}
	clock = clock.Add(time.Hour)
	if att := n.Handle(ev); att != nil || len(r.mail.sent) != 1 {
		t.Fatalf("repeat inside the window must be dropped: %+v", att)
	}
	clock = clock.Add(24 * time.Hour)
	if att := n.Handle(ev); len(att) != 1 || len(r.mail.sent) != 2 {
		t.Fatalf("after the window it flows again: %+v", att)
	}
	// the link in the low-balance mail points at the configured public origin
	if !strings.Contains(r.mail.sent[0].Body, "https://panel.example.com/recharge") {
		t.Fatalf("body: %q", r.mail.sent[0].Body)
	}
}

func TestWebhookIsSignedAndUsesFeishuSlackShape(t *testing.T) {
	r := newRig(t)
	var gotBody []byte
	var gotHeaders http.Header
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		gotBody, _ = io.ReadAll(req.Body)
		gotHeaders = req.Header.Clone()
	}))
	defer hook.Close()
	r.configure(func(s *Settings) {
		s.Webhook = Webhook{Enabled: true, URL: hook.URL, Secret: "whs"}
	})
	att := r.svc.notifier().Handle(eventbus.Event{Name: eventbus.TopupSuccess, UserID: 2, Vars: map[string]string{"amount": "7.00"}, At: time.Unix(1700000000, 0)})
	if len(att) < 1 || att[0].Channel != "webhook" || att[0].Status != "sent" {
		t.Fatalf("attempts: %+v", att)
	}
	ts := gotHeaders.Get("X-AIPanel-Timestamp")
	want := "sha256=" + SignWebhook("whs", mustAtoi(t, ts), gotBody)
	if gotHeaders.Get("X-AIPanel-Signature") != want {
		t.Fatalf("signature mismatch: %q vs %q", gotHeaders.Get("X-AIPanel-Signature"), want)
	}
	var p map[string]interface{}
	_ = json.Unmarshal(gotBody, &p)
	if p["msg_type"] != "text" || p["event"] != "topup_success" || !strings.Contains(p["text"].(string), "bob") {
		t.Fatalf("payload: %s", gotBody)
	}
	if c, _ := p["content"].(map[string]interface{}); c["text"] != p["text"] {
		t.Fatalf("feishu shape: %s", gotBody)
	}

	// a failing receiver is reported, and its URL (may carry a token) is not echoed
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { w.WriteHeader(500) }))
	defer bad.Close()
	r.configure(func(s *Settings) { s.Webhook = Webhook{Enabled: true, URL: bad.URL + "/token-abc", Secret: "x"} })
	att = r.svc.notifier().Handle(eventbus.Event{Name: eventbus.Test, UserID: 9})
	if att[0].Channel != "webhook" || att[0].Status != "failed" || strings.Contains(att[0].Error, "token-abc") {
		t.Fatalf("failure report: %+v", att[0])
	}
}

func mustAtoi(t *testing.T, s string) int64 {
	t.Helper()
	var n int64
	if _, err := fmt.Sscan(s, &n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAdminTestAndLog(t *testing.T) {
	r := newRig(t)
	r.configure(nil)
	env, rec := r.call("POST", "/api/v1/admin/support/test", nil, 9, "admin")
	if env.Code != 200 {
		t.Fatalf("test: %s", rec.Body.String())
	}
	var out struct {
		Attempts []Attempt `json:"attempts"`
	}
	decode(t, env.Data, &out)
	if len(out.Attempts) != 1 || out.Attempts[0].Channel != "email" || out.Attempts[0].Status != "sent" {
		t.Fatalf("attempts: %+v", out.Attempts)
	}
	if env, _ := r.call("POST", "/api/v1/admin/support/test", nil, 1, "employee"); env.Code == 200 {
		t.Fatal("non-admin test accepted")
	}
	env, _ = r.call("GET", "/api/v1/admin/support/notifications?pageSize=5", nil, 9, "admin")
	var list struct {
		Total int64 `json:"total"`
		List  []struct {
			Username string `json:"username"`
			Channel  string `json:"channel"`
			Status   string `json:"status"`
		} `json:"list"`
	}
	decode(t, env.Data, &list)
	if list.Total != 1 || list.List[0].Username != "root" || list.List[0].Status != "sent" {
		t.Fatalf("log: %+v", list)
	}
}

// ---- Telegram registration ----

func TestTelegramRegister(t *testing.T) {
	r := newRig(t)
	r.configure(func(s *Settings) { s.Telegram.BotUsername = ""; s.Telegram.WebhookSecret = "" })
	env, rec := r.call("POST", "/api/v1/admin/support/telegram/register", nil, 9, "admin")
	if env.Code != 200 {
		t.Fatalf("register: %s", rec.Body.String())
	}
	st := loadSettings(r.db)
	if st.Telegram.BotUsername != "panel_bot" || st.Telegram.WebhookSecret == "" {
		t.Fatalf("settings after register: %+v", st.Telegram)
	}
	if len(r.tg.hooks) != 1 || r.tg.hooks[0]["url"] != "https://panel.example.com/api/v1/support/telegram/webhook" || r.tg.hooks[0]["secret_token"] != st.Telegram.WebhookSecret {
		t.Fatalf("setWebhook: %v", r.tg.hooks)
	}

	// Telegram only talks to https endpoints
	r.configure(func(s *Settings) { s.PublicBaseURL = "http://panel.local" })
	if env, _ := r.call("POST", "/api/v1/admin/support/telegram/register", nil, 9, "admin"); env.Code != 400 {
		t.Fatalf("http base must be refused: %+v", env)
	}
}

// ---- customer-360 context ----

func TestContextIsKeyGated(t *testing.T) {
	r := newRig(t)
	get := func(q string) (int, map[string]interface{}) {
		req := httptest.NewRequest("GET", "/api/v1/support/context?"+q, nil)
		rec := httptest.NewRecorder()
		r.mux.ServeHTTP(rec, req)
		var env struct {
			Data map[string]interface{} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &env)
		return rec.Code, env.Data
	}

	if code, _ := get("key=whatever&identifier=u1"); code != 403 { // unconfigured: same answer as a wrong key
		t.Fatalf("unconfigured: %d", code)
	}
	r.configure(func(s *Settings) {
		s.Chatwoot = Chatwoot{BaseURL: "https://chat.example.com", DashboardKey: "dash-key"}
	})
	for _, q := range []string{"identifier=u1", "key=&identifier=u1", "key=nope&identifier=u1"} {
		if code, _ := get(q); code != 403 {
			t.Fatalf("%q: %d", q, code)
		}
	}
	r.db.Create(&data.PaymentOrder{OrderNo: "P1", UserID: 1, Provider: "stripe", Purpose: data.PaymentPurposeBalance, AmountUSD: 20, CreditUSD: 20, Status: data.PaymentStatusPaid, CreatedAt: time.Now()})
	r.db.Create(&data.BillingRecord{UserID: 1, Cost: 1.5, CreatedAt: time.Now()})

	code, d := get("key=dash-key&identifier=u1")
	if code != 200 || d["found"] != true || d["verified"] != true || d["balance"].(float64) != 12.5 || d["balanceTier"] != "5_to_50" {
		t.Fatalf("context: %d %v", code, d)
	}
	if d["requests7d"].(float64) != 1 || d["spend7d"].(float64) != 1.5 || len(d["orders"].([]interface{})) != 1 {
		t.Fatalf("aggregates: %v", d)
	}
	if u := d["user"].(map[string]interface{}); u["username"] != "alice" {
		t.Fatalf("user: %v", u)
	}
	if _, has := d["passwordHash"]; has || strings.Contains(fmt.Sprint(d), "PasswordHash") {
		t.Fatal("password hash leaked")
	}

	// a visitor-typed e-mail finds the account but is flagged unverified
	_, d = get("key=dash-key&email=ALICE@x.io")
	if d["found"] != true || d["verified"] != false {
		t.Fatalf("email lookup: %v", d)
	}
	if _, d = get("key=dash-key&identifier=u404"); d["found"] != false {
		t.Fatalf("unknown: %v", d)
	}
	if _, d = get("key=dash-key&identifier=bogus"); d["found"] != false {
		t.Fatalf("bogus identifier: %v", d)
	}
}

func TestContextRateLimited(t *testing.T) {
	r := newRig(t)
	r.configure(func(s *Settings) { s.Chatwoot.DashboardKey = "k" })
	var last int
	for i := 0; i < 40; i++ {
		req := httptest.NewRequest("GET", "/api/v1/support/context?key=bad", nil)
		req.RemoteAddr = "203.0.113.9:1234"
		rec := httptest.NewRecorder()
		r.mux.ServeHTTP(rec, req)
		last = rec.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("expected throttling after repeated bad keys, last=%d", last)
	}
}

// ---- Chatwoot contact sync ----

func TestChatwootSyncCreatesThenUpdates(t *testing.T) {
	r := newRig(t)
	var mu sync.Mutex
	var calls []string
	var lastBody map[string]interface{}
	existing := false
	cw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if req.Header.Get("api_access_token") != "cw-token" {
			w.WriteHeader(401)
			return
		}
		calls = append(calls, req.Method+" "+req.URL.Path)
		var b map[string]interface{}
		_ = json.NewDecoder(req.Body).Decode(&b)
		if b != nil {
			lastBody = b
		}
		switch {
		case req.Method == "GET":
			if existing {
				io.WriteString(w, `{"payload":[{"id":77,"identifier":"u1"},{"id":78,"identifier":"u10"}]}`)
			} else {
				io.WriteString(w, `{"payload":[{"id":78,"identifier":"u10"}]}`)
			}
		default:
			existing = true
			io.WriteString(w, `{}`)
		}
	}))
	defer cw.Close()
	r.configure(func(s *Settings) {
		s.Chatwoot = Chatwoot{BaseURL: cw.URL, AccountID: "3", APIToken: "cw-token", WebsiteToken: "w", IdentityKey: "k"}
	})
	if err := r.svc.syncContactNow(1); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.syncContactNow(1); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /api/v1/accounts/3/contacts/search", "POST /api/v1/accounts/3/contacts",
		"GET /api/v1/accounts/3/contacts/search", "PUT /api/v1/accounts/3/contacts/77",
	}
	if strings.Join(calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls: %v", calls)
	}
	attrs := lastBody["custom_attributes"].(map[string]interface{})
	if lastBody["identifier"] != "u1" || lastBody["email"] != "alice@x.io" || attrs["balance_tier"] != "5_to_50" {
		t.Fatalf("body: %v", lastBody)
	}
	if strings.Contains(fmt.Sprint(lastBody), "12.5") {
		t.Fatalf("the exact balance must not be synced: %v", lastBody)
	}

	// wrong token: reported without echoing it
	r.configure(func(s *Settings) {
		s.Chatwoot = Chatwoot{BaseURL: cw.URL, AccountID: "3", APIToken: "bad-token", WebsiteToken: "w", IdentityKey: "k"}
	})
	if err := r.svc.syncContactNow(1); err == nil || strings.Contains(err.Error(), "bad-token") {
		t.Fatalf("expected a clean error, got %v", err)
	}
}

func TestPreferencesRoundTrip(t *testing.T) {
	r := newRig(t)
	r.configure(nil)
	r.bindTelegram(1, "100", true)
	var view struct {
		Channels map[string]channelState `json:"channels"`
		Events   []eventState            `json:"events"`
	}
	env, _ := r.call("GET", "/api/v1/support/preferences", nil, 1, "employee")
	decode(t, env.Data, &view)
	if !view.Channels["telegram"].Bound || !view.Channels["telegram"].Available || view.Channels["telegram"].Bot != "panel_bot" || !view.Channels["email"].Available {
		t.Fatalf("channels: %+v", view.Channels)
	}
	for _, e := range view.Events {
		if !e.Enabled {
			t.Fatalf("defaults must be enabled: %+v", view.Events)
		}
	}
	env, _ = r.call("PUT", "/api/v1/support/preferences", map[string]interface{}{"events": map[string]bool{"balance_low": false}}, 1, "employee")
	decode(t, env.Data, &view)
	got := map[string]bool{}
	for _, e := range view.Events {
		got[e.Event] = e.Enabled
	}
	if got["balance_low"] || !got["topup_success"] {
		t.Fatalf("after update: %v", got)
	}
	// flipping back updates the same row
	r.call("PUT", "/api/v1/support/preferences", map[string]interface{}{"events": map[string]bool{"balance_low": true}}, 1, "employee")
	var n int64
	r.db.Model(&data.NotificationPref{}).Where("user_id = ?", 1).Count(&n)
	if n != 1 {
		t.Fatalf("expected one pref row, got %d", n)
	}
	if env, _ := r.call("PUT", "/api/v1/support/preferences", map[string]interface{}{"events": map[string]bool{"evil": true}}, 1, "employee"); env.Code != 400 {
		t.Fatal("unknown event accepted")
	}
	// one user cannot read or change another's data
	env, _ = r.call("GET", "/api/v1/support/preferences", nil, 2, "employee")
	decode(t, env.Data, &view)
	if view.Channels["telegram"].Bound {
		t.Fatal("bob sees alice's binding")
	}
}

func TestEventBusIntegration(t *testing.T) {
	r := newRig(t)
	r.configure(nil)
	r.svc.DisableSubscribe = false
	r.svc.once = sync.Once{}
	r.svc.RegisterRoutes(http.NewServeMux()) // subscribes the notifier to the bus
	eventbus.Publish(eventbus.Event{Name: eventbus.TopupSuccess, UserID: 1, Vars: map[string]string{"amount": "3.00"}})
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r.mail.mu.Lock()
		n := len(r.mail.sent)
		r.mail.mu.Unlock()
		if n == 1 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("event published on the bus was not delivered")
}

func TestTemplatesCoverEveryLanguage(t *testing.T) {
	for ev, byLang := range templates {
		for _, l := range []string{langEN, langZH, langJA} {
			tp, ok := byLang[l]
			if !ok || tp.Subject == "" || tp.Body == "" {
				t.Errorf("%s/%s missing", ev, l)
			}
		}
	}
	for k, byLang := range botTexts {
		for _, l := range []string{langEN, langZH, langJA} {
			if byLang[l] == "" {
				t.Errorf("bot text %s/%s missing", k, l)
			}
		}
	}
	if _, body, ok := render("topup_success", "fr", map[string]string{"amount": "1.00", "balance": "2.00", "orderNo": "X"}); !ok || !strings.Contains(body, "$1.00") {
		t.Fatalf("fallback to English: %q", body)
	}
	if _, _, ok := render("nope", "en", nil); ok {
		t.Fatal("unknown event rendered")
	}
}
