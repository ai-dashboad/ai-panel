package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

const bindCodeTTL = 10 * time.Minute

// identifierFor is the stable, non-PII visitor id sent to Chatwoot.
func identifierFor(userID int64) string { return "u" + strconv.FormatInt(userID, 10) }

// userIDFromIdentifier is the inverse of identifierFor (0 when s is not one of ours).
func userIDFromIdentifier(s string) int64 {
	if len(s) < 2 || s[0] != 'u' {
		return 0
	}
	id, err := strconv.ParseInt(s[1:], 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

// identityHash is Chatwoot's identity-validation value: hex HMAC-SHA256(inbox key, identifier).
func identityHash(key, identifier string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(identifier))
	return hex.EncodeToString(m.Sum(nil))
}

// widget returns what the browser needs to start the chat widget for the signed-in user.
func (s *SupportService) widget(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	st := loadSettings(s.DB)
	cw := st.Chatwoot
	if !st.Enabled || cw.BaseURL == "" || cw.WebsiteToken == "" {
		response.WriteOK(w, map[string]interface{}{"enabled": false})
		return
	}
	var u data.User
	if err := s.DB.First(&u, uid).Error; err != nil {
		fail(w, bizerr.NotFound, "user not found")
		return
	}
	out := map[string]interface{}{
		"enabled":      true,
		"baseUrl":      cw.BaseURL,
		"websiteToken": cw.WebsiteToken,
		"locale":       normalizeLang(u.Language),
	}
	// Without the inbox HMAC key the visitor stays anonymous: attributes would be spoofable.
	if cw.IdentityKey != "" {
		id := identifierFor(uid)
		name := u.DisplayName
		if name == "" {
			name = u.Username
		}
		out["identifier"] = id
		out["identifierHash"] = identityHash(cw.IdentityKey, id)
		out["name"] = name
		out["email"] = u.Email
		if cw.APIToken != "" && cw.AccountID != "" {
			go s.syncContact(uid) // best effort, throttled
		}
	}
	response.WriteOK(w, out)
}

type channelState struct {
	Available bool   `json:"available"`
	Bound     bool   `json:"bound"`
	OptIn     bool   `json:"optIn"`
	Handle    string `json:"handle,omitempty"`
	Bot       string `json:"bot,omitempty"`
}

type eventState struct {
	Event   string `json:"event"`
	Enabled bool   `json:"enabled"`
}

func (s *SupportService) preferencesView(uid int64) map[string]interface{} {
	st := loadSettings(s.DB)
	tg := channelState{Available: st.Telegram.Enabled && st.Telegram.BotToken != "" && st.Telegram.BotUsername != "", Bot: st.Telegram.BotUsername}
	var id data.ContactIdentity
	if s.DB.Where("user_id = ? AND channel = ?", uid, data.ContactTelegram).Limit(1).Find(&id).Error == nil && id.ID != 0 {
		tg.Bound, tg.OptIn, tg.Handle = true, id.OptIn, id.Handle
	}
	dc := channelState{Available: st.Discord.Enabled && st.Discord.BotToken != ""}
	var did data.ContactIdentity
	if s.DB.Where("user_id = ? AND channel = ?", uid, data.ContactDiscord).Limit(1).Find(&did).Error == nil && did.ID != 0 {
		dc.Bound, dc.OptIn, dc.Handle = true, did.OptIn, did.Handle
	}
	var oauth data.OAuthIdentity
	oauthReady := false
	if s.DB.Where("user_id = ? AND provider = ?", uid, "discord").Limit(1).Find(&oauth).Error == nil && oauth.ID != 0 {
		oauthReady = true
	}
	email := channelState{Available: st.Email.Enabled && s.notifier().mailSender() != nil, OptIn: true}

	prefs := map[string]bool{}
	var rows []data.NotificationPref
	s.DB.Where("user_id = ?", uid).Find(&rows)
	for _, p := range rows {
		prefs[p.Event] = p.Enabled
	}
	events := make([]eventState, 0, len(NotificationEvents))
	for _, e := range NotificationEvents {
		en, set := prefs[e]
		if !set {
			en = true
		}
		events = append(events, eventState{Event: e, Enabled: en})
	}
	return map[string]interface{}{
		"enabled": st.Enabled,
		"channels": map[string]channelState{
			ChannelDiscord:  dc,
			ChannelTelegram: tg,
			ChannelEmail:    email,
		},
		"discordOAuthReady": oauthReady,
		"events":            events,
	}
}

func (s *SupportService) getPreferences(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	response.WriteOK(w, s.preferencesView(uid))
}

func (s *SupportService) putPreferences(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	var in struct {
		Events map[string]bool `json:"events"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	for e, enabled := range in.Events {
		if !isUserEvent(e) {
			fail(w, bizerr.ParamError, "unknown event: "+e)
			return
		}
		var p data.NotificationPref
		s.DB.Where("user_id = ? AND event = ?", uid, e).Limit(1).Find(&p)
		if p.ID == 0 {
			if err := s.DB.Create(&data.NotificationPref{UserID: uid, Event: e, Enabled: enabled}).Error; err != nil {
				fail(w, bizerr.InternalError, "could not save")
				return
			}
			continue
		}
		if err := s.DB.Model(&data.NotificationPref{}).Where("id = ?", p.ID).Update("enabled", enabled).Error; err != nil {
			fail(w, bizerr.InternalError, "could not save")
			return
		}
	}
	response.WriteOK(w, s.preferencesView(uid))
}

func hashCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// bindStart issues a single-use code. It is only reachable from a signed-in session, which is
// what proves the chat belongs to this account (docs/SUPPORT.md 4.4).
func (s *SupportService) bindStart(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	var in struct {
		Channel string `json:"channel"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Channel != data.ContactTelegram && in.Channel != data.ContactDiscord {
		fail(w, bizerr.ParamError, "unsupported channel")
		return
	}
	st := loadSettings(s.DB)
	if in.Channel == data.ContactTelegram {
		if !st.Enabled || !st.Telegram.Enabled || st.Telegram.BotToken == "" || st.Telegram.BotUsername == "" {
			fail(w, bizerr.ServiceUnavailable, "Telegram notifications are not available")
			return
		}
	} else {
		if !st.Enabled || !st.Discord.Enabled || st.Discord.BotToken == "" {
			fail(w, bizerr.ServiceUnavailable, "Discord notifications are not available")
			return
		}
	}
	now := time.Now()
	// one live code per user/channel; expired rows are swept here to keep the table small
	s.DB.Where("(user_id = ? AND channel = ? AND used_at IS NULL) OR expires_at < ?", uid, in.Channel, now.Add(-time.Hour)).
		Delete(&data.ContactBindCode{})
	code := randomHex(12)
	row := data.ContactBindCode{CodeHash: hashCode(code), UserID: uid, Channel: in.Channel, ExpiresAt: now.Add(bindCodeTTL), CreatedAt: now}
	if err := s.DB.Create(&row).Error; err != nil {
		fail(w, bizerr.InternalError, "could not create code")
		return
	}
	out := map[string]interface{}{
		"code":      code,
		"expiresAt": row.ExpiresAt,
		"bot":       "",
		"deepLink":  "",
	}
	if in.Channel == data.ContactTelegram {
		out["bot"] = st.Telegram.BotUsername
		out["deepLink"] = "https://t.me/" + st.Telegram.BotUsername + "?start=" + code
	} else if st.Discord.ApplicationID != "" {
		out["bot"] = st.Discord.ApplicationID
		out["deepLink"] = "https://discord.com/users/" + st.Discord.ApplicationID
	}
	response.WriteOK(w, out)
}

// bindDiscordOAuth copies an existing Discord OAuth identity into contact_identity for notifications.
func (s *SupportService) bindDiscordOAuth(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	st := loadSettings(s.DB)
	if !st.Enabled || !st.Discord.Enabled || st.Discord.BotToken == "" {
		fail(w, bizerr.ServiceUnavailable, "Discord notifications are not available")
		return
	}
	var oauth data.OAuthIdentity
	if err := s.DB.Where("user_id = ? AND provider = ?", uid, "discord").Limit(1).Find(&oauth).Error; err != nil || oauth.ID == 0 {
		fail(w, bizerr.ParamError, "no Discord OAuth identity linked; use a bind code instead")
		return
	}
	ext := strings.TrimSpace(oauth.Subject)
	if ext == "" {
		fail(w, bizerr.ParamError, "Discord OAuth subject missing")
		return
	}
	now := time.Now()
	var existing data.ContactIdentity
	if s.DB.Where("channel = ? AND external_id = ?", data.ContactDiscord, ext).Limit(1).Find(&existing).Error == nil && existing.ID != 0 && existing.UserID != uid {
		fail(w, bizerr.Conflict, "this Discord account is already linked to another user")
		return
	}
	_ = s.DB.Where("user_id = ? AND channel = ?", uid, data.ContactDiscord).Delete(&data.ContactIdentity{})
	handle := oauth.DisplayName
	if handle == "" {
		handle = oauth.Login
	}
	if handle == "" {
		handle = ext
	}
	id := data.ContactIdentity{
		UserID: uid, Channel: data.ContactDiscord, ExternalID: ext, Handle: handle,
		Locale: "", OptIn: true, VerifiedAt: now, CreatedAt: now,
	}
	if err := s.DB.Create(&id).Error; err != nil {
		fail(w, bizerr.InternalError, "could not bind Discord")
		return
	}
	response.WriteOK(w, s.preferencesView(uid))
}

func (s *SupportService) unbind(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	ch := strings.TrimSpace(r.PathValue("channel"))
	if ch != data.ContactTelegram && ch != data.ContactDiscord {
		fail(w, bizerr.ParamError, "unsupported channel")
		return
	}
	s.DB.Where("user_id = ? AND channel = ?", uid, ch).Delete(&data.ContactIdentity{})
	response.WriteOK(w, s.preferencesView(uid))
}
