package service

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/demo"
	"gorm.io/gorm"
)

const discordAPI = "https://discord.com/api/v10"

// discordInteractions handles Discord HTTP Interactions (Ed25519 verified).
// Supports PING and application commands /start|/stop|/resume|/help for binding.
func (s *SupportService) discordInteractions(w http.ResponseWriter, r *http.Request) {
	st := loadSettings(s.DB)
	if !st.Enabled || !st.Discord.Enabled || st.Discord.PublicKey == "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !verifyDiscordInteraction(st.Discord.PublicKey, r.Header.Get("X-Signature-Ed25519"), r.Header.Get("X-Signature-Timestamp"), body) {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}
	var in struct {
		Type int `json:"type"`
		Data *struct {
			Name    string `json:"name"`
			Options []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"options"`
		} `json:"data"`
		Member *struct {
			User *discordUser `json:"user"`
		} `json:"member"`
		User   *discordUser `json:"user"`
		Locale string       `json:"locale"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// type 1 = PING
	if in.Type == 1 {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"type":1}`))
		return
	}
	// type 2 = APPLICATION_COMMAND
	if in.Type != 2 || in.Data == nil {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"type":4,"data":{"content":"Unsupported interaction.","flags":64}}`))
		return
	}
	u := in.User
	if u == nil && in.Member != nil {
		u = in.Member.User
	}
	if u == nil || u.ID == "" {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"type":4,"data":{"content":"No user.","flags":64}}`))
		return
	}
	lang := in.Locale
	if lang == "" {
		lang = u.Locale
	}
	cmd := strings.ToLower(strings.TrimSpace(in.Data.Name))
	arg := ""
	for _, o := range in.Data.Options {
		if o.Name == "code" || o.Name == "token" {
			arg = strings.TrimSpace(o.Value)
		}
	}
	content := s.handleDiscordCommand(st, u.ID, u.Username, lang, cmd, arg)
	resp, _ := json.Marshal(map[string]any{
		"type": 4,
		"data": map[string]any{"content": content, "flags": 64},
	})
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(resp)
}

type discordUser struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Locale   string `json:"locale"`
}

func (s *SupportService) handleDiscordCommand(st Settings, userID, username, lang, cmd, arg string) string {
	switch cmd {
	case "start", "link":
		if arg == "" {
			return botText("help_discord", lang)
		}
		switch s.consumeBindCodeFor(arg, data.ContactDiscord, userID, username, lang) {
		case bindOK:
			return botText("bound_discord", lang)
		case bindTaken:
			return botText("taken_discord", lang)
		default:
			return botText("badcode", lang)
		}
	case "stop", "resume":
		var id data.ContactIdentity
		if s.DB.Where("channel = ? AND external_id = ?", data.ContactDiscord, userID).Limit(1).Find(&id).Error != nil || id.ID == 0 {
			return botText("notlinked", lang)
		}
		on := cmd == "resume"
		s.DB.Model(&data.ContactIdentity{}).Where("id = ?", id.ID).Update("opt_in", on)
		if on {
			return botText("resumed", lang)
		}
		return botText("stopped", lang)
	default:
		return botText("help_discord", lang)
	}
}

// handleDiscordDM mirrors Telegram DM commands for Gateway-delivered private messages.
func (s *SupportService) handleDiscordDM(st Settings, userID, username, lang, text string) {
	if demo.Enabled() {
		return
	}
	text = strings.TrimSpace(text)
	cmd, arg := text, ""
	if i := strings.IndexAny(text, " \n\t"); i >= 0 {
		cmd, arg = text[:i], strings.TrimSpace(text[i+1:])
	}
	cmd = strings.TrimPrefix(strings.ToLower(cmd), "/")
	if cmd == "start" || cmd == "stop" || cmd == "resume" || cmd == "help" || cmd == "link" {
		msg := s.handleDiscordCommand(st, userID, username, lang, cmd, arg)
		_ = s.notifier().discordDM(st.Discord.BotToken, userID, msg)
		return
	}
	// Non-command: relay to Chatwoot when enabled.
	if st.Discord.RelayEnabled {
		s.relayDiscordToChatwoot(st, userID, username, text)
	}
}

func verifyDiscordInteraction(publicKeyHex, sigHex, timestamp string, body []byte) bool {
	pk, err := hex.DecodeString(strings.TrimSpace(publicKeyHex))
	if err != nil || len(pk) != ed25519.PublicKeySize {
		return false
	}
	sig, err := hex.DecodeString(strings.TrimSpace(sigHex))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	msg := append([]byte(timestamp), body...)
	return ed25519.Verify(ed25519.PublicKey(pk), msg, sig)
}

// consumeBindCodeFor is the channel-generic bind (Telegram + Discord).
func (s *SupportService) consumeBindCodeFor(code, channel, ext, username, lang string) bindResult {
	if len(code) > 64 {
		return bindBad
	}
	result := bindBad
	now := time.Now()
	err := data.RetryTx(s.DB, func(tx *gorm.DB) error {
		result = bindBad
		var existing data.ContactIdentity
		var bc data.ContactBindCode
		if err := tx.Where("code_hash = ? AND used_at IS NULL AND expires_at > ?", hashCode(code), now).Limit(1).Find(&bc).Error; err != nil {
			return err
		}
		if bc.ID == 0 || bc.Channel != channel {
			return nil
		}
		if err := tx.Where("channel = ? AND external_id = ?", channel, ext).Limit(1).Find(&existing).Error; err != nil {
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
			return nil
		}
		if err := tx.Where("user_id = ? AND channel = ?", bc.UserID, channel).Delete(&data.ContactIdentity{}).Error; err != nil {
			return err
		}
		id := data.ContactIdentity{
			UserID: bc.UserID, Channel: channel, ExternalID: ext, Handle: username,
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

// ---- Discord REST helpers (Notifier) ----

func (n *Notifier) discordAPIBase() string {
	if n.DiscordAPI != "" {
		return strings.TrimRight(n.DiscordAPI, "/")
	}
	return discordAPI
}

func (n *Notifier) discordDM(token, recipientID, content string) error {
	if demo.Enabled() {
		return errors.New("discord: demo mode does not send")
	}
	if token == "" || recipientID == "" || content == "" {
		return errors.New("discord: missing fields")
	}
	// open (or reuse) DM channel
	chBody, _ := json.Marshal(map[string]string{"recipient_id": recipientID})
	var ch struct {
		ID string `json:"id"`
	}
	if err := n.discordCall(token, http.MethodPost, "/users/@me/channels", chBody, &ch); err != nil {
		return err
	}
	if ch.ID == "" {
		return errors.New("discord: no dm channel")
	}
	msg, _ := json.Marshal(map[string]string{"content": truncateRunes(content, 1900)})
	return n.discordCall(token, http.MethodPost, "/channels/"+ch.ID+"/messages", msg, nil)
}

func (n *Notifier) discordCall(token, method, path string, payload []byte, result interface{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	var rdr io.Reader
	if payload != nil {
		rdr = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, n.discordAPIBase()+path, rdr)
	if err != nil {
		return errors.New("discord: bad request")
	}
	req.Header.Set("Authorization", "Bot "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.client().Do(req)
	if err != nil {
		return scrub(err.Error(), token)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return scrub(fmt.Sprintf("discord: HTTP %d", resp.StatusCode), token)
	}
	if result != nil && len(raw) > 0 {
		return json.Unmarshal(raw, result)
	}
	return nil
}

func truncateRunes(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func (n *Notifier) sendDiscordTo(st Settings, u data.User, subject, body string) Attempt {
	a := Attempt{Channel: ChannelDiscord}
	if !st.Discord.Enabled || st.Discord.BotToken == "" {
		a.Status = "skipped"
		return a
	}
	var id data.ContactIdentity
	if err := n.DB.Where("user_id = ? AND channel = ?", u.ID, data.ContactDiscord).Limit(1).Find(&id).Error; err != nil || id.ID == 0 || !id.OptIn {
		a.Status = "skipped"
		return a
	}
	text := subject
	if body != "" {
		text += "\n\n" + body
	}
	if err := n.discordDM(st.Discord.BotToken, id.ExternalID, text); err != nil {
		a.Status, a.Error = "failed", err.Error()
		return a
	}
	a.Status = "sent"
	return a
}
