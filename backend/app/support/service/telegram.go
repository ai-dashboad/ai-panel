package service

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"gorm.io/gorm"
)

type tgUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		From *struct {
			ID           int64  `json:"id"`
			IsBot        bool   `json:"is_bot"`
			Username     string `json:"username"`
			FirstName    string `json:"first_name"`
			LanguageCode string `json:"language_code"`
		} `json:"from"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
		Text string `json:"text"`
	} `json:"message"`
}

// telegramWebhook receives bot updates. Authenticity: Telegram echoes the secret_token we set in
// setWebhook in X-Telegram-Bot-Api-Secret-Token (constant-time compared). Always answers 200 to
// valid callers so Telegram does not retry forever.
func (s *SupportService) telegramWebhook(w http.ResponseWriter, r *http.Request) {
	st := loadSettings(s.DB)
	want := st.Telegram.WebhookSecret
	got := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	if !st.Enabled || !st.Telegram.Enabled || want == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var up tgUpdate
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&up); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
	m := up.Message
	if m == nil || m.From == nil || m.From.IsBot || m.Chat.Type != "private" || m.Chat.ID == 0 {
		return
	}
	s.handleTelegramMessage(st, m.Chat.ID, m.From.Username, m.From.LanguageCode, strings.TrimSpace(m.Text))
}

// handleTelegramMessage implements /start <code>, /stop, /resume and /help.
func (s *SupportService) handleTelegramMessage(st Settings, chatID int64, username, lang, text string) {
	n := s.notifier()
	reply := func(key string, l string) {
		_ = n.telegramSend(st.Telegram.BotToken, strconv.FormatInt(chatID, 10), botText(key, l))
	}
	ext := strconv.FormatInt(chatID, 10)

	cmd, arg := text, ""
	if i := strings.IndexAny(text, " \n\t"); i >= 0 {
		cmd, arg = text[:i], strings.TrimSpace(text[i+1:])
	}
	// "/start@MyBot" form used in groups; accept it for private chats too
	if i := strings.IndexByte(cmd, '@'); i >= 0 {
		cmd = cmd[:i]
	}
	cmd = strings.ToLower(cmd)

	switch cmd {
	case "/start":
		if arg == "" {
			reply("help", lang)
			return
		}
		switch s.consumeBindCode(arg, ext, username, lang) {
		case bindOK:
			reply("bound", lang)
		case bindTaken:
			reply("taken", lang)
		default:
			reply("badcode", lang)
		}
	case "/stop", "/resume":
		var id data.ContactIdentity
		if s.DB.Where("channel = ? AND external_id = ?", data.ContactTelegram, ext).Limit(1).Find(&id).Error != nil || id.ID == 0 {
			reply("notlinked", lang)
			return
		}
		on := cmd == "/resume"
		s.DB.Model(&data.ContactIdentity{}).Where("id = ?", id.ID).Update("opt_in", on)
		if on {
			reply("resumed", lang)
		} else {
			reply("stopped", lang)
		}
	default:
		reply("help", lang)
	}
}

type bindResult int

const (
	bindOK bindResult = iota
	bindBad
	bindTaken
)

// consumeBindCode atomically spends a code and (re)binds the chat to the code's user.
func (s *SupportService) consumeBindCode(code, ext, username, lang string) bindResult {
	if len(code) > 64 {
		return bindBad
	}
	result := bindBad
	now := time.Now()
	err := data.RetryTx(s.DB, func(tx *gorm.DB) error {
		result = bindBad
		// the chat may belong to someone else already: refuse before burning the code
		var existing data.ContactIdentity
		var bc data.ContactBindCode
		if err := tx.Where("code_hash = ? AND used_at IS NULL AND expires_at > ?", hashCode(code), now).Limit(1).Find(&bc).Error; err != nil {
			return err
		}
		if bc.ID == 0 || bc.Channel != data.ContactTelegram {
			return nil
		}
		if err := tx.Where("channel = ? AND external_id = ?", data.ContactTelegram, ext).Limit(1).Find(&existing).Error; err != nil {
			return err
		}
		if existing.ID != 0 && existing.UserID != bc.UserID {
			result = bindTaken
			return nil
		}
		r := tx.Model(&data.ContactBindCode{}).Where("id = ? AND used_at IS NULL", bc.ID).Update("used_at", now)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected == 0 {
			return nil // lost the race: someone else spent it
		}
		// one telegram identity per user: replace whatever was bound before
		if err := tx.Where("user_id = ? AND channel = ?", bc.UserID, data.ContactTelegram).Delete(&data.ContactIdentity{}).Error; err != nil {
			return err
		}
		id := data.ContactIdentity{
			UserID: bc.UserID, Channel: data.ContactTelegram, ExternalID: ext, Handle: username,
			Locale: normalizeLang(lang), OptIn: true, VerifiedAt: now, CreatedAt: now,
		}
		if err := tx.Create(&id).Error; err != nil {
			return err
		}
		result = bindOK
		return nil
	})
	if err != nil {
		return bindBad
	}
	return result
}
