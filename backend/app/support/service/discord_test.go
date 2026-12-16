package service

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/eventbus"
)

func TestVerifyDiscordInteraction(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"type":1}`)
	ts := "1234567890"
	sig := ed25519.Sign(priv, append([]byte(ts), body...))
	if !verifyDiscordInteraction(hex.EncodeToString(pub), hex.EncodeToString(sig), ts, body) {
		t.Fatal("expected valid signature")
	}
	if verifyDiscordInteraction(hex.EncodeToString(pub), hex.EncodeToString(sig), "bad", body) {
		t.Fatal("expected invalid on wrong timestamp")
	}
}

func TestDiscordInteractionsPing(t *testing.T) {
	r := newRig(t)
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	r.configure(func(s *Settings) {
		s.Enabled = true
		s.Discord = Discord{Enabled: true, PublicKey: hex.EncodeToString(pub), BotToken: "tok"}
	})
	body := []byte(`{"type":1}`)
	ts := "1700000000"
	sig := ed25519.Sign(priv, append([]byte(ts), body...))
	req := httptest.NewRequest("POST", "/api/v1/support/discord/interactions", bytes.NewReader(body))
	req.Header.Set("X-Signature-Ed25519", hex.EncodeToString(sig))
	req.Header.Set("X-Signature-Timestamp", ts)
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out["type"] != float64(1) {
		t.Fatalf("want type 1, got %#v", out)
	}
}

func TestDiscordBindAndNotifyPrefersDiscord(t *testing.T) {
	r := newRig(t)
	dc := newFakeDiscord(t)
	r.configure(func(s *Settings) {
		s.Enabled = true
		s.Discord = Discord{Enabled: true, BotToken: "bot-tok", PublicKey: "ab"}
		s.Channels = []string{ChannelDiscord, ChannelTelegram, ChannelEmail}
		s.Email.Enabled = false
		s.Telegram.Enabled = false
	})
	n := r.svc.notifier()
	n.DiscordAPI = dc.srv.URL

	env, _ := r.call("POST", "/api/v1/support/bind/start", map[string]string{"channel": "discord"}, 1, "employee")
	if env.Code != 200 {
		t.Fatalf("bind start: %+v", env)
	}
	var start map[string]any
	decode(t, env.Data, &start)
	code, _ := start["code"].(string)
	if code == "" {
		t.Fatal("missing code")
	}
	if got := r.svc.consumeBindCodeFor(code, data.ContactDiscord, "999888", "alice", "en"); got != bindOK {
		t.Fatalf("bind result %v", got)
	}

	att := n.Handle(eventbus.Event{Name: eventbus.CallQuota, UserID: 1, Vars: map[string]string{"model": "m1"}})
	if len(att) != 1 || att[0].Channel != ChannelDiscord || att[0].Status != "sent" {
		t.Fatalf("attempts %+v msgs=%d", att, len(dc.messages()))
	}
	msgs := dc.messages()
	if len(msgs) == 0 || !strings.Contains(msgs[0], "m1") {
		t.Fatalf("discord msgs %#v", msgs)
	}
}

func TestDiscordOAuthBind(t *testing.T) {
	r := newRig(t)
	r.configure(func(s *Settings) {
		s.Enabled = true
		s.Discord = Discord{Enabled: true, BotToken: "tok"}
	})
	r.db.Create(&data.OAuthIdentity{UserID: 1, Provider: "discord", Subject: "discord-sub-1", DisplayName: "alice#1", CreatedAt: time.Now()})
	env, _ := r.call("POST", "/api/v1/support/bind/discord-oauth", nil, 1, "employee")
	if env.Code != 200 {
		t.Fatalf("oauth bind: %+v", env)
	}
	var id data.ContactIdentity
	r.db.Where("user_id = ? AND channel = ?", 1, data.ContactDiscord).First(&id)
	if id.ExternalID != "discord-sub-1" || !id.OptIn {
		t.Fatalf("identity %+v", id)
	}
}

func TestSupportChannelThreadUnique(t *testing.T) {
	r := newRig(t)
	now := time.Now()
	row := data.SupportChannelThread{
		Channel: data.ContactDiscord, ExternalThreadID: "dm:1",
		ChatwootConversationID: 10, UserID: 1, UpdatedAt: now, CreatedAt: now,
	}
	if err := r.db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	dup := row
	dup.ID = 0
	dup.ChatwootConversationID = 11
	if err := r.db.Create(&dup).Error; err == nil {
		t.Fatal("expected unique violation")
	}
}

func TestChatwootHMAC(t *testing.T) {
	body := []byte(`{"event":"message_created"}`)
	mac := hmac.New(sha256.New, []byte("sec"))
	mac.Write(body)
	sum := hex.EncodeToString(mac.Sum(nil))
	if !verifyChatwootHMAC("sec", body, "sha256="+sum) {
		t.Fatal("expected ok")
	}
	if verifyChatwootHMAC("sec", body, "sha256=dead") {
		t.Fatal("expected fail")
	}
}

type fakeDiscord struct {
	srv  *httptest.Server
	mu   sync.Mutex
	msgs []string
}

func newFakeDiscord(t *testing.T) *fakeDiscord {
	f := &fakeDiscord{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		raw, _ := io.ReadAll(r.Body)
		switch {
		case strings.HasSuffix(r.URL.Path, "/users/@me/channels"):
			io.WriteString(w, `{"id":"ch-1"}`)
		case strings.Contains(r.URL.Path, "/messages"):
			var body map[string]string
			_ = json.Unmarshal(raw, &body)
			f.msgs = append(f.msgs, body["content"])
			io.WriteString(w, `{"id":"m1"}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeDiscord) messages() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.msgs...)
}
