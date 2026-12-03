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
		}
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
	defer func() {
		_ = s.DB.Create(&data.RequestLog{
			RequestID: requestID, UserID: userID, APIKeyID: keyID, ModelID: req.Model,
			ProviderCode: provider.ProviderCode, Mode: mode, LatencyMs: time.Since(started).Milliseconds(),
			CreatedAt: time.Now(),
		}).Error
	}()

	if upstreamKey == "" {
		resp := map[string]interface{}{
			"id": "chatcmpl-" + requestID[:8], "object": "chat.completion",
			"created": time.Now().Unix(), "model": req.Model,
			"choices": []map[string]interface{}{{
				"index": 0,
				"message": map[string]interface{}{
					"role": "assistant",
					"content": fmt.Sprintf("[ai-panel] mode=%s routed %s via %s (no upstream key — demo response).", mode, req.Model, provider.ProviderCode),
				},
				"finish_reason": "stop",
			}},
			"usage": map[string]interface{}{"prompt_tokens": 12, "completion_tokens": 24, "total_tokens": 36},
		}
		if userID > 0 {
			_ = s.DB.Create(&data.BillingRecord{
				UserID: userID, APIKeyID: keyID, ModelID: req.Model,
				InputTokens: 12, OutputTokens: 24, Cost: 0.0001, RequestID: requestID, CreatedAt: time.Now(),
			}).Error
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
		response.WriteFail(w, 200, bizerr.ServiceUnavailable, err.Error())
		return
	}
	defer uresp.Body.Close()
	out, _ := io.ReadAll(uresp.Body)
	ct := uresp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/json"
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(uresp.StatusCode)
	_, _ = w.Write(out)

	if userID > 0 && uresp.StatusCode < 300 {
		_ = s.DB.Create(&data.BillingRecord{
			UserID: userID, APIKeyID: keyID, ModelID: req.Model, RequestID: requestID, CreatedAt: time.Now(),
		}).Error
	}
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
