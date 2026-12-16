package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/demo"
)

// relayDiscordToChatwoot creates/reuses a Chatwoot conversation for a bound Discord user and posts the message.
func (s *SupportService) relayDiscordToChatwoot(st Settings, discordUserID, username, text string) {
	if demo.Enabled() || !st.Discord.RelayEnabled {
		return
	}
	cw := st.Chatwoot
	if cw.BaseURL == "" || cw.APIToken == "" || cw.AccountID == "" || cw.InboxID == "" {
		_ = s.notifier().discordDM(st.Discord.BotToken, discordUserID, botText("help_discord", "en"))
		return
	}
	var id data.ContactIdentity
	if s.DB.Where("channel = ? AND external_id = ?", data.ContactDiscord, discordUserID).Limit(1).Find(&id).Error != nil || id.ID == 0 {
		_ = s.notifier().discordDM(st.Discord.BotToken, discordUserID, botText("help_discord", "en"))
		return
	}
	client := &chatwootClient{base: cw.BaseURL, account: cw.AccountID, token: cw.APIToken, http: s.notifier().client()}
	_ = s.syncContactNow(id.UserID)

	threadKey := "dm:" + discordUserID
	var thr data.SupportChannelThread
	s.DB.Where("channel = ? AND external_thread_id = ?", data.ContactDiscord, threadKey).Limit(1).Find(&thr)
	convID := thr.ChatwootConversationID
	if convID == 0 {
		contactID, err := client.findContact(identifierFor(id.UserID))
		if err != nil || contactID == 0 {
			_ = client.upsertContact(identifierFor(id.UserID), map[string]interface{}{
				"identifier": identifierFor(id.UserID),
				"name":       username,
			})
			contactID, _ = client.findContact(identifierFor(id.UserID))
		}
		if contactID == 0 {
			return
		}
		inboxID, _ := strconv.ParseInt(cw.InboxID, 10, 64)
		cid, err := client.createConversation(inboxID, contactID, text)
		if err != nil || cid == 0 {
			return
		}
		now := time.Now()
		thr = data.SupportChannelThread{
			Channel: data.ContactDiscord, ExternalThreadID: threadKey,
			ChatwootConversationID: cid, UserID: id.UserID, UpdatedAt: now, CreatedAt: now,
		}
		_ = s.DB.Create(&thr).Error
		return
	}
	_ = client.createMessage(convID, text)
	s.DB.Model(&data.SupportChannelThread{}).Where("id = ?", thr.ID).Update("updated_at", time.Now())
}

// chatwootWebhook receives agent messages and forwards them to Discord DM / support channel.
func (s *SupportService) chatwootWebhook(w http.ResponseWriter, r *http.Request) {
	st := loadSettings(s.DB)
	if !st.Enabled || !st.Discord.RelayEnabled {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if secret := st.Chatwoot.WebhookSecret; secret != "" {
		sig := r.Header.Get("X-Chatwoot-Signature")
		if sig == "" {
			sig = r.Header.Get("X-Hub-Signature-256")
		}
		if !verifyChatwootHMAC(secret, body, sig) {
			http.Error(w, "invalid signature", http.StatusUnauthorized)
			return
		}
	}
	var ev struct {
		Event   string `json:"event"`
		Message *struct {
			ID             int64  `json:"id"`
			Content        string `json:"content"`
			MessageType    string `json:"message_type"` // incoming | outgoing
			Private        bool   `json:"private"`
			ConversationID int64  `json:"conversation_id"`
			Sender         *struct {
				Type string `json:"type"` // user | contact | agent_bot
			} `json:"sender"`
		} `json:"message"`
		Conversation *struct {
			ID int64 `json:"id"`
		} `json:"conversation"`
		// alternate shape used by some Chatwoot versions
		ID             int64  `json:"id"`
		Content        string `json:"content"`
		MessageType    any    `json:"message_type"`
		Private        bool   `json:"private"`
		ConversationID int64  `json:"conversation_id"`
	}
	if err := json.Unmarshal(body, &ev); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
	if demo.Enabled() {
		return
	}

	content := ""
	convID := int64(0)
	private := false
	fromAgent := false
	if ev.Message != nil {
		content = strings.TrimSpace(ev.Message.Content)
		convID = ev.Message.ConversationID
		private = ev.Message.Private
		fromAgent = ev.Message.MessageType == "outgoing" || (ev.Message.Sender != nil && ev.Message.Sender.Type == "user")
	} else if ev.Event == "message_created" || ev.Content != "" {
		content = strings.TrimSpace(ev.Content)
		convID = ev.ConversationID
		if ev.Conversation != nil && convID == 0 {
			convID = ev.Conversation.ID
		}
		private = ev.Private
		switch v := ev.MessageType.(type) {
		case string:
			fromAgent = v == "outgoing" || v == "1"
		case float64:
			fromAgent = int(v) == 1
		}
	}
	if content == "" || convID == 0 || private || !fromAgent {
		return
	}

	var thr data.SupportChannelThread
	if s.DB.Where("channel = ? AND chatwoot_conversation_id = ?", data.ContactDiscord, convID).Limit(1).Find(&thr).Error != nil || thr.ID == 0 {
		return
	}
	// external_thread_id is "dm:<discordUserId>" for DMs
	ext := thr.ExternalThreadID
	if strings.HasPrefix(ext, "dm:") {
		userID := strings.TrimPrefix(ext, "dm:")
		_ = s.notifier().discordDM(st.Discord.BotToken, userID, content)
		return
	}
	if st.Discord.SupportChannelID != "" {
		_ = s.notifier().discordChannelMessage(st.Discord.BotToken, st.Discord.SupportChannelID, content)
	}
}

func verifyChatwootHMAC(secret string, body []byte, header string) bool {
	header = strings.TrimSpace(header)
	if header == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	want := hex.EncodeToString(mac.Sum(nil))
	got := header
	if strings.HasPrefix(strings.ToLower(got), "sha256=") {
		got = got[7:]
	}
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(got)), []byte(strings.ToLower(want))) == 1
}

func (c *chatwootClient) createConversation(inboxID, contactID int64, message string) (int64, error) {
	body := map[string]interface{}{
		"inbox_id":   inboxID,
		"contact_id": contactID,
		"status":     "open",
		"message":    map[string]string{"content": message},
	}
	var out struct {
		ID int64 `json:"id"`
	}
	if _, err := c.do(http.MethodPost, "/conversations", body, &out); err != nil {
		return 0, err
	}
	if out.ID == 0 {
		return 0, errors.New("chatwoot: no conversation id")
	}
	return out.ID, nil
}

func (c *chatwootClient) createMessage(conversationID int64, content string) error {
	_, err := c.do(http.MethodPost, fmt.Sprintf("/conversations/%d/messages", conversationID), map[string]interface{}{
		"content":      content,
		"message_type": "incoming",
		"private":      false,
	}, nil)
	return err
}

func (n *Notifier) discordChannelMessage(token, channelID, content string) error {
	if demo.Enabled() {
		return errors.New("discord: demo mode does not send")
	}
	msg, _ := json.Marshal(map[string]string{"content": truncateRunes(content, 1900)})
	return n.discordCall(token, http.MethodPost, "/channels/"+channelID+"/messages", msg, nil)
}
