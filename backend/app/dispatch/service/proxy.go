package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	billing "github.com/ai-dashboad/ai-panel/backend/app/billing/service"
	routing "github.com/ai-dashboad/ai-panel/backend/app/routing/service"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/modelmap"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"github.com/google/uuid"
)

func (s *ChatService) registerExtraRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/models", s.openAIModels)
	mux.HandleFunc("GET /api/v1/models/openai", s.openAIModels)
	mux.HandleFunc("POST /v1/completions", s.proxyOpenAIPath("/completions"))
	mux.HandleFunc("POST /api/v1/completions", s.proxyOpenAIPath("/completions"))
	mux.HandleFunc("POST /v1/embeddings", s.proxyOpenAIPath("/embeddings"))
	mux.HandleFunc("POST /api/v1/embeddings", s.proxyOpenAIPath("/embeddings"))
	mux.HandleFunc("POST /v1/messages", s.anthropicMessages)
	mux.HandleFunc("POST /api/v1/messages", s.anthropicMessages)
	mux.HandleFunc("POST /v1/messages/count_tokens", s.proxyAnthropicPath("/v1/messages/count_tokens"))
	mux.HandleFunc("POST /api/v1/messages/count_tokens", s.proxyAnthropicPath("/v1/messages/count_tokens"))
	mux.HandleFunc("POST /v1/images/generations", s.proxyOpenAIPath("/images/generations"))
	mux.HandleFunc("POST /api/v1/images/generations", s.proxyOpenAIPath("/images/generations"))
	mux.HandleFunc("POST /v1/wand/{path...}", s.wandProxy)
	mux.HandleFunc("POST /api/v1/wand/{path...}", s.wandProxy)
}

func (s *ChatService) openAIModels(w http.ResponseWriter, r *http.Request) {
	var rows []data.Model
	s.DB.Where("deleted = ? AND enabled = ?", false, true).Order("id asc").Find(&rows)
	rows = s.filterVisibleModels(r, rows)    // hide models that mappings restrict to other user groups
	rows = s.filterKeyAllowedModels(r, rows) // per-key allow-list when a Panel API key is presented
	dataOut := make([]map[string]interface{}, 0, len(rows))
	for _, m := range rows {
		dataOut = append(dataOut, map[string]interface{}{
			"id": m.ModelID, "object": "model", "created": m.CreatedAt.Unix(),
			"owned_by": m.ProviderCode,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"object": "list", "data": dataOut})
}

func (s *ChatService) proxyOpenAIPath(suffix string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.proxyGeneric(w, r, "openai", suffix)
	}
}

func (s *ChatService) proxyAnthropicPath(suffix string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.proxyGeneric(w, r, "anthropic", suffix)
	}
}

func (s *ChatService) anthropicMessages(w http.ResponseWriter, r *http.Request) {
	s.serveLLM(w, r, protoAnthropic)
}

func (s *ChatService) wandProxy(w http.ResponseWriter, r *http.Request) {
	sub := r.PathValue("path")
	s.proxyGeneric(w, r, "wand", "/wand/"+sub)
}

func (s *ChatService) proxyGeneric(w http.ResponseWriter, r *http.Request, kind, suffix string) {
	body, _ := io.ReadAll(r.Body)
	var raw map[string]interface{}
	_ = json.Unmarshal(body, &raw)
	modelID, _ := raw["model"].(string)
	userID, keyID, ok := s.authAPIKey(w, r)
	if !ok {
		return
	}
	adm, admitted := s.admit(w, r, protoChat, userID, keyID, raw, body) // rate limit (limits.go); no prepaid hold on these paths
	if !admitted {
		return
	}
	defer adm.Close()
	if err := billing.EnsureBalance(s.DB, userID); err != nil {
		response.WriteFail(w, 200, bizerr.InsufficientQuota, err.Error())
		return
	}

	var model data.Model
	var provider data.Provider
	mode := "direct"
	if modelID != "" {
		if !s.keyModelAllowed(keyID, modelID) {
			response.WriteFail(w, 200, bizerr.Forbidden, "This API key is not allowed to use model: "+modelID)
			return
		}
		if err := s.DB.Where("model_id = ? AND deleted = ? AND enabled = ?", modelID, false, true).First(&model).Error; err != nil {
			response.WriteFail(w, 200, bizerr.ModelNotFound, "Model not found: "+modelID)
			return
		}
		cands, m := routing.ResolveProviderCandidates(s.DB, model)
		mode = m
		if len(cands) == 0 {
			response.WriteFail(w, 200, bizerr.ModelUnavailable, "Provider unavailable")
			return
		}
		provider = cands[0]
	} else {
		// embeddings/images may omit; pick first openai provider
		if err := s.DB.Where("protocol = ? AND deleted = ? AND enabled = ?", "openai", false, true).
			Order("priority asc").First(&provider).Error; err != nil {
			response.WriteFail(w, 200, bizerr.ModelUnavailable, "No openai provider")
			return
		}
	}

	sel, _ := s.pool().Pick(provider, nil)
	upstreamKey := ""
	if sel != nil {
		upstreamKey = sel.Secret
	}
	body, upModel := s.mapRequest(userID, modelID, provider, body) // model mapping (public -> upstream)
	requestID := uuid.NewString()
	started := time.Now()
	statusCode := 200
	success := false
	inTok, outTok := int64(0), int64(0)
	defer func() {
		_ = s.DB.Create(&data.RequestLog{
			RequestID: requestID, UserID: userID, APIKeyID: keyID, ModelID: modelID,
			ProviderCode: provider.ProviderCode, Mode: mode, StatusCode: statusCode, Success: success,
			LatencyMs: time.Since(started).Milliseconds(), InputTokens: inTok, OutputTokens: outTok,
			CreatedAt: time.Now(),
		}).Error
	}()

	if upstreamKey == "" {
		response.WriteFail(w, 200, bizerr.ModelUnavailable, "Upstream API key required for "+suffix)
		return
	}

	base := strings.TrimRight(provider.BaseURL, "/")
	url := base + suffix
	if kind == "anthropic" {
		if strings.HasPrefix(suffix, "/v1/") {
			url = strings.TrimSuffix(base, "/v1") + suffix
		}
	}
	// generic proxy endpoints are buffered: bound them with the non-stream timeout
	ctx, cancelUp := context.WithTimeout(r.Context(), s.timeouts().NonStream)
	defer cancelUp()
	ureq, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	ureq.Header.Set("Content-Type", "application/json")
	ureq.Header.Set("Authorization", "Bearer "+upstreamKey)
	if kind == "anthropic" {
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
	out = modelmap.EchoModel(out, upModel, modelID)
	s.reportGeneric(sel, uresp)
	if uresp.StatusCode < 300 {
		inTok, outTok = parseUsage(out)
		if inTok == 0 && outTok == 0 {
			inTok, outTok = parseAnthropicUsage(out)
		}
		adm.reconcile(inTok + outTok)
		cacheR, cacheW := parseCacheUsage(out)
		cost := 0.0
		if model.ModelID != "" {
			cost = billing.EstimateCostDetailed(model, inTok, outTok, cacheR, cacheW, time.Now())
		}
		if cost <= 0 && (inTok+outTok) > 0 {
			cost = 0.000001
		}
		if cost > 0 {
			_ = billing.ChargeUsage(s.DB, userID, keyID, modelID, provider.ProviderCode, inTok, outTok, cost, requestID)
		}
		s.pool().AddUsage(sel, inTok+outTok)
		success = true
	}
	ct := uresp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/json"
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(uresp.StatusCode)
	_, _ = w.Write(out)
}

func parseAnthropicUsage(body []byte) (int64, int64) {
	var raw map[string]interface{}
	if json.Unmarshal(body, &raw) != nil {
		return 0, 0
	}
	usage, _ := raw["usage"].(map[string]interface{})
	if usage == nil {
		return 0, 0
	}
	return asInt64(usage["input_tokens"]), asInt64(usage["output_tokens"])
}

func parseCacheUsage(body []byte) (int64, int64) {
	var raw map[string]interface{}
	if json.Unmarshal(body, &raw) != nil {
		return 0, 0
	}
	usage, _ := raw["usage"].(map[string]interface{})
	if usage == nil {
		return 0, 0
	}
	read := asInt64(usage["cache_read_input_tokens"])
	if read == 0 {
		read = asInt64(usage["cache_read_tokens"])
	}
	write := asInt64(usage["cache_creation_input_tokens"])
	if write == 0 {
		write = asInt64(usage["cache_write_tokens"])
	}
	return read, write
}
