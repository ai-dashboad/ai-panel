package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

type ChatService struct {
	DB   *gorm.DB
	HTTP *http.Client
	// Timeouts bound upstream calls (zero fields use defaults). Streams have no total timeout.
	Timeouts Timeouts
}

func NewChatService(db *gorm.DB) *ChatService {
	return &ChatService{DB: db, HTTP: &http.Client{Transport: newUpstreamTransport()}}
}

// newUpstreamTransport has no overall timeout (streams may run for minutes);
// dial/TLS are bounded here, header/idle/total limits are enforced per attempt.
func newUpstreamTransport() *http.Transport {
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		MaxIdleConns:          200,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       90 * time.Second,
		ExpectContinueTimeout: time.Second,
		DisableCompression:    true, // keep SSE un-buffered by gzip
		ForceAttemptHTTP2:     true,
	}
}

func (s *ChatService) timeouts() Timeouts { return s.Timeouts.withDefaults() }

// LongRunning reports whether the request path may legitimately stream for a long time,
// so a global request deadline must not be applied to it.
func LongRunning(path string) bool {
	switch path {
	case "/v1/chat/completions", "/api/v1/chat/completions",
		"/v1/messages", "/api/v1/messages",
		"/v1/responses", "/api/v1/responses",
		"/v1/completions", "/api/v1/completions":
		return true
	}
	return false
}

func (s *ChatService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/chat/completions", s.chat)
	mux.HandleFunc("POST /v1/chat/completions", s.chat)
	mux.HandleFunc("POST /api/v1/responses", s.responses)
	mux.HandleFunc("POST /v1/responses", s.responses)
	mux.HandleFunc("GET /api/v1/providers/health", s.providerHealth)
	s.registerExtraRoutes(mux)
}

func (s *ChatService) chat(w http.ResponseWriter, r *http.Request) { s.serveLLM(w, r, protoChat) }
func (s *ChatService) responses(w http.ResponseWriter, r *http.Request) {
	s.serveLLM(w, r, protoResponses)
}

// writeDemoChat is the opt-in (AI_PANEL_DEMO_CHAT=1) local demo reply; it keeps the legacy panel envelope.
func writeDemoChat(w http.ResponseWriter, requestID, modelID, mode, providerCode string, cost float64) {
	resp := map[string]interface{}{
		"id": "chatcmpl-" + requestID[:8], "object": "chat.completion",
		"created": time.Now().Unix(), "model": modelID,
		"choices": []map[string]interface{}{{
			"index": 0,
			"message": map[string]interface{}{
				"role":    "assistant",
				"content": fmt.Sprintf("[ai-panel] mode=%s routed %s via %s (demo; charged $%.6f).", mode, modelID, providerCode, cost),
			},
			"finish_reason": "stop",
		}},
		"usage": map[string]interface{}{"prompt_tokens": 12, "completion_tokens": 24, "total_tokens": 36},
	}
	response.WriteOK(w, resp)
}

// authenticate resolves the Panel API key from "Authorization: Bearer" or "x-api-key" (Anthropic SDKs).
func (s *ChatService) authenticate(r *http.Request) (int64, string, bool) {
	apiKey := ""
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		apiKey = strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	if apiKey == "" {
		apiKey = strings.TrimSpace(r.Header.Get("x-api-key"))
	}
	if apiKey == "" {
		return 0, "", false
	}
	sum := sha256.Sum256([]byte(apiKey))
	hash := hex.EncodeToString(sum[:])
	var k data.APIKey
	if err := s.DB.Where("key_hash = ? AND deleted = ? AND status = 1", hash, false).First(&k).Error; err != nil {
		return 0, "", false
	}
	now := time.Now()
	_ = s.DB.Model(&k).Update("last_used_at", &now).Error
	return k.UserID, k.KeyID, true
}

// authAPIKey is the panel-envelope variant used by the generic proxy endpoints.
func (s *ChatService) authAPIKey(w http.ResponseWriter, r *http.Request) (int64, string, bool) {
	uid, kid, ok := s.authenticate(r)
	if !ok {
		response.WriteFail(w, 401, bizerr.APIKeyInvalid, "valid API key required")
	}
	return uid, kid, ok
}

func resolveUpstreamKey(db *gorm.DB, provider data.Provider) string {
	if provider.APIKey != "" {
		return provider.APIKey
	}
	var pk data.ProviderAPIKey
	if err := db.Where("provider_id = ? AND enabled = ?", provider.ID, true).First(&pk).Error; err == nil {
		return pk.KeyCipher
	}
	return ""
}

func anyUpstreamKey(db *gorm.DB, providers []data.Provider) bool {
	for _, p := range providers {
		if resolveUpstreamKey(db, p) != "" {
			return true
		}
	}
	return false
}

func demoChatEnabled() bool {
	v := strings.TrimSpace(os.Getenv("AI_PANEL_DEMO_CHAT"))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}

func parseUsage(body []byte) (int64, int64) {
	var raw map[string]interface{}
	if json.Unmarshal(body, &raw) != nil {
		return 0, 0
	}
	usage, _ := raw["usage"].(map[string]interface{})
	if usage == nil {
		return 0, 0
	}
	in := asInt64(usage["prompt_tokens"])
	out := asInt64(usage["completion_tokens"])
	if in == 0 {
		in = asInt64(usage["input_tokens"])
	}
	if out == 0 {
		out = asInt64(usage["output_tokens"])
	}
	return in, out
}

func asInt64(v interface{}) int64 {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case int64:
		return t
	case int:
		return int64(t)
	case json.Number:
		i, _ := t.Int64()
		return i
	default:
		return 0
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func bumpProviderKeyUsage(db *gorm.DB, providerID, tokens int64) {
	var pk data.ProviderAPIKey
	if err := db.Where("provider_id = ? AND enabled = ?", providerID, true).First(&pk).Error; err != nil {
		return
	}
	_ = db.Model(&pk).Updates(map[string]interface{}{
		"used_quota_today": gorm.Expr("used_quota_today + ?", tokens),
		"total_requests":   gorm.Expr("total_requests + 1"),
		"total_tokens":     gorm.Expr("total_tokens + ?", tokens),
		"last_used_at":     time.Now(),
	}).Error
}

func (s *ChatService) providerHealth(w http.ResponseWriter, r *http.Request) {
	var rows []data.Provider
	s.DB.Where("deleted = ?", false).Find(&rows)
	list := make([]map[string]interface{}, 0, len(rows))
	for _, p := range rows {
		status := "DOWN"
		if p.Enabled && p.HealthStatus == 1 {
			status = "UP"
		}
		list = append(list, map[string]interface{}{
			"provider": p.ProviderCode, "name": p.ProviderName, "status": status, "enabled": p.Enabled,
			"protocol": p.Protocol,
		})
	}
	response.WriteOK(w, list)
}
