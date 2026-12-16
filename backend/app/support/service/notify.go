package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/eventbus"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mailer"
	"gorm.io/gorm"
)

// Attempt is the outcome of one delivery channel for one event.
type Attempt struct {
	Channel string `json:"channel"`
	Status  string `json:"status"` // sent | failed | skipped
	Error   string `json:"error,omitempty"`
}

// Notifier turns bus events into messages on the configured channels.
type Notifier struct {
	DB *gorm.DB
	// HTTP is used for Telegram / webhook calls. Nil = a client with a 10s timeout.
	HTTP *http.Client
	// TelegramAPI overrides https://api.telegram.org (tests).
	TelegramAPI string
	// DiscordAPI overrides https://discord.com/api/v10 (tests).
	DiscordAPI string
	// Mail overrides the SMTP sender (tests). Nil = system.Mailer (DB then env); no SMTP = email unavailable.
	Mail mailer.Sender
	// Now overrides the clock (tests).
	Now func() time.Time
}

func (n *Notifier) now() time.Time {
	if n.Now != nil {
		return n.Now()
	}
	return time.Now()
}

func (n *Notifier) client() *http.Client {
	if n.HTTP != nil {
		return n.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (n *Notifier) telegramBase() string {
	if n.TelegramAPI != "" {
		return strings.TrimRight(n.TelegramAPI, "/")
	}
	return "https://api.telegram.org"
}

func (n *Notifier) mailSender() mailer.Sender {
	if n.Mail != nil {
		return n.Mail
	}
	return system.Mailer(n.DB)
}

// Subscribe wires the notifier to the global event bus.
func (n *Notifier) Subscribe() {
	eventbus.Subscribe(func(e eventbus.Event) { n.Handle(e) })
}

// Handle delivers one event. It never panics on bad data and returns what it tried (the admin
// "send test" endpoint shows it).
func (n *Notifier) Handle(ev eventbus.Event) []Attempt {
	st := loadSettings(n.DB)
	if !st.Enabled {
		return nil
	}

	if ev.DedupKey != "" && ev.DedupWindow > 0 && n.recentlySent(ev.DedupKey, ev.DedupWindow) {
		return nil
	}

	var user data.User
	if ev.UserID > 0 {
		if err := n.DB.First(&user, ev.UserID).Error; err != nil {
			return nil // user vanished; nothing to tell
		}
	}

	vars := map[string]string{}
	for k, v := range ev.Vars {
		vars[k] = v
	}
	if ev.UserID > 0 {
		var acc data.BillingAccount
		if n.DB.Where("user_id = ?", ev.UserID).Limit(1).Find(&acc).Error == nil {
			if _, ok := vars["balance"]; !ok {
				vars["balance"] = fmt.Sprintf("%.2f", acc.Balance)
			}
		}
	}
	base := n.publicBase(st)
	if _, ok := vars["url"]; !ok {
		vars["url"] = base + "/recharge"
	}
	if _, ok := vars["connectUrl"]; !ok {
		vars["connectUrl"] = base + "/connect"
	}
	if _, ok := vars["usageUrl"]; !ok {
		vars["usageUrl"] = base + "/usage"
	}

	var attempts []Attempt
	record := func(a Attempt) {
		attempts = append(attempts, a)
		n.logAttempt(ev, a)
	}

	// 1. integration webhook: always, independent of the user's own preferences (it is the
	//    operator's channel, e.g. a Slack/Feishu group).
	if st.Webhook.Enabled && st.Webhook.URL != "" {
		record(n.sendWebhook(st, ev, user, vars))
	}

	// 2. personal channels, first success wins.
	if ev.UserID == 0 || !n.eventEnabled(ev.UserID, ev.Name) {
		return attempts
	}
	subject, body, ok := render(ev.Name, user.Language, vars)
	if !ok {
		return attempts
	}
	for _, ch := range st.Channels {
		a := Attempt{Channel: ch}
		switch ch {
		case ChannelDiscord:
			a = n.sendDiscordTo(st, user, subject, body)
		case ChannelTelegram:
			a = n.sendTelegramTo(st, user, subject, body)
		case ChannelEmail:
			a = n.sendEmail(st, user, subject, body)
		default:
			continue
		}
		if a.Status == "skipped" { // not applicable for this user; try the next channel quietly
			continue
		}
		record(a)
		if a.Status == "sent" {
			break
		}
	}
	return attempts
}

func (n *Notifier) eventEnabled(userID int64, event string) bool {
	if event == "test" {
		return true
	}
	var p data.NotificationPref
	err := n.DB.Where("user_id = ? AND event = ?", userID, event).Limit(1).Find(&p).Error
	if err != nil || p.ID == 0 {
		return true
	}
	return p.Enabled
}

func (n *Notifier) recentlySent(key string, window time.Duration) bool {
	var c int64
	n.DB.Model(&data.NotificationLog{}).
		Where("dedup_key = ? AND status = ? AND created_at > ?", key, "sent", n.now().Add(-window)).
		Count(&c)
	return c > 0
}

func (n *Notifier) logAttempt(ev eventbus.Event, a Attempt) {
	msg := a.Error
	if len(msg) > 500 {
		msg = msg[:500]
	}
	_ = n.DB.Create(&data.NotificationLog{
		UserID: ev.UserID, Event: ev.Name, Channel: a.Channel, Status: a.Status,
		Error: msg, DedupKey: ev.DedupKey, CreatedAt: n.now(),
	}).Error
}

// publicBase returns the externally reachable origin without trailing slash ("" if unknown).
func (n *Notifier) publicBase(st Settings) string {
	return publicBaseFor(n.DB, st)
}

// ---- Telegram ----

func (n *Notifier) sendTelegramTo(st Settings, u data.User, subject, body string) Attempt {
	a := Attempt{Channel: ChannelTelegram}
	if !st.Telegram.Enabled || st.Telegram.BotToken == "" {
		a.Status = "skipped"
		return a
	}
	var id data.ContactIdentity
	if err := n.DB.Where("user_id = ? AND channel = ?", u.ID, data.ContactTelegram).Limit(1).Find(&id).Error; err != nil || id.ID == 0 || !id.OptIn {
		a.Status = "skipped"
		return a
	}
	if err := n.telegramSend(st.Telegram.BotToken, id.ExternalID, subject+"\n\n"+body); err != nil {
		a.Status, a.Error = "failed", err.Error()
		return a
	}
	a.Status = "sent"
	return a
}

// telegramSend posts a plain-text message. Errors never contain the bot token.
func (n *Notifier) telegramSend(token, chatID, text string) error {
	payload, _ := json.Marshal(map[string]interface{}{
		"chat_id": chatID, "text": text, "disable_web_page_preview": true,
	})
	return n.telegramCall(token, "sendMessage", payload, nil)
}

// telegramCall invokes a Bot API method; result (if non-nil) receives the "result" JSON.
func (n *Notifier) telegramCall(token, method string, payload []byte, result interface{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	endpoint := n.telegramBase() + "/bot" + token + "/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return errors.New("telegram: bad request")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.client().Do(req)
	if err != nil {
		return scrub(err.Error(), token)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var env struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	_ = json.Unmarshal(raw, &env)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !env.OK {
		d := env.Description
		if d == "" {
			d = "HTTP " + strconv.Itoa(resp.StatusCode)
		}
		return scrub("telegram: "+d, token)
	}
	if result != nil {
		return json.Unmarshal(env.Result, result)
	}
	return nil
}

func scrub(msg, secret string) error {
	if secret != "" {
		msg = strings.ReplaceAll(msg, secret, "***")
	}
	return errors.New(msg)
}

// ---- email ----

func (n *Notifier) sendEmail(st Settings, u data.User, subject, body string) Attempt {
	a := Attempt{Channel: ChannelEmail}
	sender := n.mailSender()
	if !st.Email.Enabled || sender == nil || strings.TrimSpace(u.Email) == "" {
		a.Status = "skipped"
		return a
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := sender.Send(ctx, mailer.Message{To: u.Email, Subject: subject, Body: body}); err != nil {
		a.Status, a.Error = "failed", err.Error()
		return a
	}
	a.Status = "sent"
	return a
}

// ---- generic webhook ----

// webhookPayload is shaped so Slack ("text"), Feishu ("msg_type"+"content.text") and custom
// receivers ("event", "userId", ...) can all consume it unchanged.
func webhookPayload(ev eventbus.Event, u data.User, subject, body string) []byte {
	text := "[AI Panel] " + subject
	if body != "" {
		text += "\n" + body
	}
	if u.ID > 0 {
		text += "\nuser: " + u.Username
	}
	b, _ := json.Marshal(map[string]interface{}{
		"msg_type": "text",
		"content":  map[string]string{"text": text},
		"text":     text,
		"event":    ev.Name,
		"userId":   ev.UserID,
		"username": u.Username,
		"vars":     ev.Vars,
		"ts":       ev.At.Unix(),
	})
	return b
}

// SignWebhook returns the hex HMAC-SHA256 of "<ts>.<body>" that receivers verify (header
// X-AIPanel-Signature: sha256=<hex>, X-AIPanel-Timestamp: <ts>).
func SignWebhook(secret string, ts int64, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(ts, 10)))
	m.Write([]byte("."))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

func (n *Notifier) sendWebhook(st Settings, ev eventbus.Event, u data.User, vars map[string]string) Attempt {
	a := Attempt{Channel: ChannelWebhook}
	subject, body, ok := render(ev.Name, langEN, vars)
	if !ok {
		subject, body = ev.Name, ""
	}
	payload := webhookPayload(ev, u, subject, body)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, st.Webhook.URL, bytes.NewReader(payload))
	if err != nil {
		a.Status, a.Error = "failed", "invalid webhook url"
		return a
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "AI-Panel-Notifier")
	if st.Webhook.Secret != "" {
		ts := n.now().Unix()
		req.Header.Set("X-AIPanel-Timestamp", strconv.FormatInt(ts, 10))
		req.Header.Set("X-AIPanel-Signature", "sha256="+SignWebhook(st.Webhook.Secret, ts, payload))
	}
	resp, err := n.client().Do(req)
	if err != nil {
		a.Status, a.Error = "failed", scrub(err.Error(), st.Webhook.URL).Error()
		return a
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		a.Status, a.Error = "failed", "HTTP "+strconv.Itoa(resp.StatusCode)
		return a
	}
	a.Status = "sent"
	return a
}
