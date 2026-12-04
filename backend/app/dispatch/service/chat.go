package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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
	mux.HandleFunc("GET /api/v1/providers/health", s.providerHealth)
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

	apiKey := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	userID := int64(0)
	keyID := ""
	if apiKey != "" {
		sum := sha256.Sum256([]byte(apiKey))
		hash := hex.EncodeToString(sum[:])
		var k data.APIKey
		if err := s.DB.Where("key_hash = ? AND deleted = ? AND status = 1", hash, false).First(&k).Error; err == nil {
			userID = k.UserID
			keyID = k.KeyID
			now := time.Now()
			_ = s.DB.Model(&k).Update("last_used_at", &now).Error
		}
	}
	if userID == 0 {
		response.WriteFail(w, 401, bizerr.APIKeyInvalid, "valid API key required")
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
	provider, mode, err := routing.ResolveProvider(s.DB, model)
	if err != nil {
		response.WriteFail(w, 200, bizerr.ModelUnavailable, "Provider unavailable")
		return
	}

	upstreamKey := provider.APIKey
	if upstreamKey == "" {
		var pk data.ProviderAPIKey
		if err := s.DB.Where("provider_id = ? AND enabled = ?", provider.ID, true).First(&pk).Error; err == nil {
			upstreamKey = pk.KeyCipher
		}
	}

	requestID := uuid.NewString()
	started := time.Now()
	statusCode := 200
	defer func() {
		_ = s.DB.Create(&data.RequestLog{
			RequestID: requestID, UserID: userID, APIKeyID: keyID, ModelID: req.Model,
			ProviderCode: provider.ProviderCode, Mode: mode, StatusCode: statusCode,
			LatencyMs: time.Since(started).Milliseconds(), CreatedAt: time.Now(),
		}).Error
	}()

	if upstreamKey == "" {
		inTok, outTok := int64(12), int64(24)
		cost := billing.EstimateCost(model, inTok, outTok)
		if cost <= 0 {
			cost = 0.0001
		}
		if err := billing.ChargeUsage(s.DB, userID, keyID, req.Model, provider.ProviderCode, inTok, outTok, cost, requestID); err != nil {
			response.WriteFail(w, 200, bizerr.InsufficientQuota, err.Error())
			return
		}
		resp := map[string]interface{}{
			"id": "chatcmpl-" + requestID[:8], "object": "chat.completion",
			"created": time.Now().Unix(), "model": req.Model,
			"choices": []map[string]interface{}{{
				"index": 0,
				"message": map[string]interface{}{
					"role": "assistant",
					"content": fmt.Sprintf("[ai-panel] mode=%s routed %s via %s (demo; charged $%.6f).", mode, req.Model, provider.ProviderCode, cost),
				},
				"finish_reason": "stop",
			}},
			"usage": map[string]interface{}{"prompt_tokens": inTok, "completion_tokens": outTok, "total_tokens": inTok + outTok},
		}
		response.WriteOK(w, resp)
		return
	}

	upstreamURL := strings.TrimRight(provider.BaseURL, "/") + "/chat/completions"
	ureq, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(body))
	ureq.Header.Set("Content-Type", "application/json")
	ureq.Header.Set("Authorization", "Bearer "+upstreamKey)
	if provider.ProviderCode == "anthropic" {
		ureq.Header.Set("x-api-key", upstreamKey)
		ureq.Header.Set("anthropic-version", "2023-06-01")
	}
	uresp, err := s.HTTP.Do(ureq)
	if err != nil {
		statusCode = 503
		response.WriteFail(w, 200, bizerr.ServiceUnavailable, err.Error())
		return
	}
	defer uresp.Body.Close()
	out, _ := io.ReadAll(uresp.Body)
	statusCode = uresp.StatusCode
	ct := uresp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/json"
	}

	if uresp.StatusCode < 300 {
		inTok, outTok := parseUsage(out)
		cost := billing.EstimateCost(model, inTok, outTok)
		if cost <= 0 && (inTok+outTok) > 0 {
			cost = 0.000001
		}
		_ = billing.ChargeUsage(s.DB, userID, keyID, req.Model, provider.ProviderCode, inTok, outTok, cost, requestID)
		bumpProviderKeyUsage(s.DB, provider.ID, inTok+outTok)
	}

	w.Header().Set("Content-Type", ct)
	w.WriteHeader(uresp.StatusCode)
	_, _ = w.Write(out)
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
	return asInt64(usage["prompt_tokens"]), asInt64(usage["completion_tokens"])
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
		})
	}
	response.WriteOK(w, list)
}
