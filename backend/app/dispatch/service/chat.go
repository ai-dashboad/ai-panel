package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	billing "github.com/ai-dashboad/ai-panel/backend/app/billing/service"
	routing "github.com/ai-dashboad/ai-panel/backend/app/routing/service"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ChatService struct {
	DB   *gorm.DB
	HTTP *http.Client
}

func NewChatService(db *gorm.DB) *ChatService {
	return &ChatService{DB: db, HTTP: &http.Client{Timeout: 120 * time.Second}}
}

func (s *ChatService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/chat/completions", s.chat)
	mux.HandleFunc("POST /v1/chat/completions", s.chat)
	mux.HandleFunc("POST /api/v1/responses", s.responses)
	mux.HandleFunc("POST /v1/responses", s.responses)
	mux.HandleFunc("GET /api/v1/providers/health", s.providerHealth)
	s.registerExtraRoutes(mux)
}

type chatReq struct {
	Model  string `json:"model"`
	Stream bool   `json:"stream"`
}

func (s *ChatService) chat(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var req chatReq
	if err := json.Unmarshal(body, &req); err != nil || req.Model == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "model required")
		return
	}

	userID, keyID, ok := s.authAPIKey(w, r)
	if !ok {
		return
	}
	if err := billing.EnsureBalance(s.DB, userID); err != nil {
		if be, ok := err.(*bizerr.BizError); ok {
			response.WriteFail(w, 200, be.Code, be.Message)
		} else {
			response.WriteFail(w, 200, bizerr.InsufficientQuota, err.Error())
		}
		return
	}

	var model data.Model
	if err := s.DB.Where("model_id = ? AND deleted = ? AND enabled = ?", req.Model, false, true).First(&model).Error; err != nil {
		response.WriteFail(w, 200, bizerr.ModelNotFound, "Model not found: "+req.Model)
		return
	}
	candidates, mode := routing.ResolveProviderCandidates(s.DB, model)
	if len(candidates) == 0 {
		response.WriteFail(w, 200, bizerr.ModelUnavailable, "Provider unavailable")
		return
	}

	requestID := uuid.NewString()
	started := time.Now()
	statusCode := 200
	inTok, outTok := int64(0), int64(0)
	success := false
	usedProvider := candidates[0]
	errMsg := ""

	defer func() {
		_ = s.DB.Create(&data.RequestLog{
			RequestID: requestID, UserID: userID, APIKeyID: keyID, ModelID: req.Model,
			ProviderCode: usedProvider.ProviderCode, Mode: mode, StatusCode: statusCode,
			Success: success, LatencyMs: time.Since(started).Milliseconds(),
			InputTokens: inTok, OutputTokens: outTok, ErrorMessage: truncate(errMsg, 500),
			CreatedAt: time.Now(),
		}).Error
	}()

	// Optional local-only demo when AI_PANEL_DEMO_CHAT=1. Production must have upstream keys.
	if !anyUpstreamKey(s.DB, candidates) {
		if !demoChatEnabled() {
			statusCode = 503
			errMsg = "No upstream key available"
			response.WriteFail(w, 200, bizerr.ModelUnavailable, "No upstream key available — configure Providers API keys")
			return
		}
		usedProvider = candidates[0]
		inTok, outTok = 12, 24
		cost := billing.EstimateCost(model, inTok, outTok)
		if cost <= 0 {
			cost = 0.0001
		}
		if err := billing.ChargeUsage(s.DB, userID, keyID, req.Model, usedProvider.ProviderCode, inTok, outTok, cost, requestID); err != nil {
			response.WriteFail(w, 200, bizerr.InsufficientQuota, err.Error())
			return
		}
		success = true
		resp := map[string]interface{}{
			"id": "chatcmpl-" + requestID[:8], "object": "chat.completion",
			"created": time.Now().Unix(), "model": req.Model,
			"choices": []map[string]interface{}{{
				"index": 0,
				"message": map[string]interface{}{
					"role": "assistant",
					"content": fmt.Sprintf("[ai-panel] mode=%s routed %s via %s (demo; charged $%.6f).", mode, req.Model, usedProvider.ProviderCode, cost),
				},
				"finish_reason": "stop",
			}},
			"usage": map[string]interface{}{"prompt_tokens": inTok, "completion_tokens": outTok, "total_tokens": inTok + outTok},
		}
		response.WriteOK(w, resp)
		return
	}

	var lastErr error
	for _, provider := range candidates {
		upstreamKey := resolveUpstreamKey(s.DB, provider)
		if upstreamKey == "" {
			continue
		}
		usedProvider = provider
		outBody, code, ct, err := s.forwardChat(r, provider, upstreamKey, body, req.Model)
		if err != nil {
			lastErr = err
			errMsg = err.Error()
			statusCode = 503
			continue
		}
		statusCode = code
		if code >= 300 {
			lastErr = fmt.Errorf("upstream %s status %d: %s", provider.ProviderCode, code, truncate(string(outBody), 200))
			errMsg = lastErr.Error()
			continue
		}
		inTok, outTok = parseUsage(outBody)
		cacheR, cacheW := parseCacheUsage(outBody)
		cost := billing.EstimateCostDetailed(model, inTok, outTok, cacheR, cacheW, time.Now())
		if cost <= 0 && (inTok+outTok) > 0 {
			cost = 0.000001
		}
		_ = billing.ChargeUsage(s.DB, userID, keyID, req.Model, provider.ProviderCode, inTok, outTok, cost, requestID)
		bumpProviderKeyUsage(s.DB, provider.ID, inTok+outTok)
		success = true
		if ct == "" {
			ct = "application/json"
		}
		w.Header().Set("Content-Type", ct)
		w.WriteHeader(code)
		_, _ = w.Write(outBody)
		return
	}

	statusCode = 503
	if lastErr != nil {
		response.WriteFail(w, 200, bizerr.ServiceUnavailable, lastErr.Error())
		return
	}
	response.WriteFail(w, 200, bizerr.ModelUnavailable, "No upstream key available")
}

func (s *ChatService) responses(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var raw map[string]interface{}
	_ = json.Unmarshal(body, &raw)
	modelID, _ := raw["model"].(string)
	if modelID == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "model required")
		return
	}
	userID, keyID, ok := s.authAPIKey(w, r)
	if !ok {
		return
	}
	var model data.Model
	if err := s.DB.Where("model_id = ? AND deleted = ? AND enabled = ?", modelID, false, true).First(&model).Error; err != nil {
		response.WriteFail(w, 200, bizerr.ModelNotFound, "Model not found")
		return
	}
	candidates, mode := routing.ResolveProviderCandidates(s.DB, model)
	requestID := uuid.NewString()
	started := time.Now()
	statusCode := 200
	success := false
	used := data.Provider{ProviderCode: model.ProviderCode}
	defer func() {
		_ = s.DB.Create(&data.RequestLog{
			RequestID: requestID, UserID: userID, APIKeyID: keyID, ModelID: modelID,
			ProviderCode: used.ProviderCode, Mode: mode, StatusCode: statusCode, Success: success,
			LatencyMs: time.Since(started).Milliseconds(), CreatedAt: time.Now(),
		}).Error
	}()
	for _, p := range candidates {
		if p.Protocol != "responses" && p.ProviderCode != "openai" && p.ProviderCode != "azure" {
			continue
		}
		key := resolveUpstreamKey(s.DB, p)
		if key == "" {
			continue
		}
		used = p
		url := strings.TrimRight(p.BaseURL, "/") + "/responses"
		ureq, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, url, bytes.NewReader(body))
		ureq.Header.Set("Content-Type", "application/json")
		ureq.Header.Set("Authorization", "Bearer "+key)
		uresp, err := s.HTTP.Do(ureq)
		if err != nil {
			statusCode = 503
			continue
		}
		out, _ := io.ReadAll(uresp.Body)
		uresp.Body.Close()
		statusCode = uresp.StatusCode
		if uresp.StatusCode >= 300 {
			continue
		}
		success = true
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(uresp.StatusCode)
		_, _ = w.Write(out)
		return
	}
	response.WriteFail(w, 200, bizerr.ModelUnavailable, "No responses-capable upstream")
}

func (s *ChatService) forwardChat(r *http.Request, provider data.Provider, upstreamKey string, body []byte, modelID string) ([]byte, int, string, error) {
	proto := provider.Protocol
	if proto == "" {
		if provider.ProviderCode == "anthropic" {
			proto = "anthropic"
		} else {
			proto = "openai"
		}
	}

	base := strings.TrimRight(provider.BaseURL, "/")
	var upstreamURL string
	var payload []byte
	var err error

	switch proto {
	case "anthropic":
		// Official Anthropic host uses /v1/messages (base may be api.anthropic.com or .../v1).
		if strings.HasSuffix(base, "/v1") {
			upstreamURL = base + "/messages"
		} else {
			upstreamURL = base + "/v1/messages"
		}
		payload, err = OpenAIChatToAnthropic(body)
		if err != nil {
			return nil, 0, "", err
		}
	case "responses":
		upstreamURL = base + "/responses"
		payload = body
	default:
		upstreamURL = base + "/chat/completions"
		payload = body
	}

	ureq, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(payload))
	ureq.Header.Set("Content-Type", "application/json")
	if proto == "anthropic" {
		ureq.Header.Set("x-api-key", upstreamKey)
		ureq.Header.Set("anthropic-version", "2023-06-01")
	} else {
		ureq.Header.Set("Authorization", "Bearer "+upstreamKey)
	}
	uresp, err := s.HTTP.Do(ureq)
	if err != nil {
		return nil, 0, "", err
	}
	defer uresp.Body.Close()
	out, _ := io.ReadAll(uresp.Body)
	ct := uresp.Header.Get("Content-Type")
	if proto == "anthropic" && uresp.StatusCode < 300 {
		mapped, err := AnthropicToOpenAIChat(out, modelID)
		if err != nil {
			return out, uresp.StatusCode, ct, err
		}
		return mapped, uresp.StatusCode, "application/json", nil
	}
	return out, uresp.StatusCode, ct, nil
}

func (s *ChatService) authAPIKey(w http.ResponseWriter, r *http.Request) (int64, string, bool) {
	apiKey := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if apiKey == "" {
		response.WriteFail(w, 401, bizerr.APIKeyInvalid, "valid API key required")
		return 0, "", false
	}
	sum := sha256.Sum256([]byte(apiKey))
	hash := hex.EncodeToString(sum[:])
	var k data.APIKey
	if err := s.DB.Where("key_hash = ? AND deleted = ? AND status = 1", hash, false).First(&k).Error; err != nil {
		response.WriteFail(w, 401, bizerr.APIKeyInvalid, "valid API key required")
		return 0, "", false
	}
	now := time.Now()
	_ = s.DB.Model(&k).Update("last_used_at", &now).Error
	return k.UserID, k.KeyID, true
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
