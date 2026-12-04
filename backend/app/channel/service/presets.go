package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

type providerPreset struct {
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	BaseURL       string   `json:"baseUrl"`
	Protocol      string   `json:"protocol"`
	DefaultModels []string `json:"defaultModels"`
	GetKeyURL     string   `json:"getKeyUrl"`
	DocsURL       string   `json:"docsUrl"`
}

func allPresets() []providerPreset {
	return []providerPreset{
		{Code: "openai", Name: "OpenAI", BaseURL: "https://api.openai.com/v1", Protocol: "openai", DefaultModels: []string{"gpt-4o", "gpt-4o-mini", "o3-mini"}, GetKeyURL: "https://platform.openai.com/api-keys", DocsURL: "https://platform.openai.com/docs"},
		{Code: "azure", Name: "Azure OpenAI", BaseURL: "https://YOUR_RESOURCE.openai.azure.com", Protocol: "openai", DefaultModels: []string{"gpt-4o"}, GetKeyURL: "https://portal.azure.com", DocsURL: "https://learn.microsoft.com/azure/ai-services/openai/"},
		{Code: "anthropic", Name: "Anthropic", BaseURL: "https://api.anthropic.com", Protocol: "anthropic", DefaultModels: []string{"claude-sonnet-4", "claude-opus-4"}, GetKeyURL: "https://console.anthropic.com/settings/keys", DocsURL: "https://docs.anthropic.com"},
		{Code: "google", Name: "Google AI", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai/", Protocol: "openai", DefaultModels: []string{"gemini-2.0-flash"}, GetKeyURL: "https://aistudio.google.com/apikey", DocsURL: "https://ai.google.dev/gemini-api/docs"},
		{Code: "deepseek", Name: "DeepSeek", BaseURL: "https://api.deepseek.com", Protocol: "openai", DefaultModels: []string{"deepseek-chat", "deepseek-reasoner"}, GetKeyURL: "https://platform.deepseek.com/api_keys", DocsURL: "https://api-docs.deepseek.com"},
		{Code: "moonshot", Name: "Moonshot / Kimi", BaseURL: "https://api.moonshot.cn/v1", Protocol: "openai", DefaultModels: []string{"kimi-k2.5", "moonshot-v1-128k"}, GetKeyURL: "https://platform.moonshot.cn/console/api-keys", DocsURL: "https://platform.moonshot.cn/docs"},
		{Code: "zhipu", Name: "Zhipu GLM", BaseURL: "https://open.bigmodel.cn/api/paas/v4", Protocol: "openai", DefaultModels: []string{"glm-4", "glm-4-flash"}, GetKeyURL: "https://open.bigmodel.cn/usercenter/apikeys", DocsURL: "https://open.bigmodel.cn/dev/api"},
		{Code: "qwen", Name: "Qwen / DashScope", BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", Protocol: "openai", DefaultModels: []string{"qwen-plus", "qwen-max"}, GetKeyURL: "https://dashscope.console.aliyun.com/apiKey", DocsURL: "https://help.aliyun.com/zh/model-studio/"},
		{Code: "minimax", Name: "MiniMax", BaseURL: "https://api.minimax.chat/v1", Protocol: "openai", DefaultModels: []string{"MiniMax-Text-01"}, GetKeyURL: "https://platform.minimaxi.com", DocsURL: "https://platform.minimaxi.com/document"},
		{Code: "openrouter", Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", Protocol: "openai", DefaultModels: []string{"openrouter/auto"}, GetKeyURL: "https://openrouter.ai/keys", DocsURL: "https://openrouter.ai/docs"},
		{Code: "siliconflow", Name: "SiliconFlow", BaseURL: "https://api.siliconflow.cn/v1", Protocol: "openai", DefaultModels: []string{"deepseek-ai/DeepSeek-V3"}, GetKeyURL: "https://cloud.siliconflow.cn/account/ak", DocsURL: "https://docs.siliconflow.cn"},
		{Code: "stepfun", Name: "StepFun", BaseURL: "https://api.stepfun.com/v1", Protocol: "openai", DefaultModels: []string{"step-2-16k"}, GetKeyURL: "https://platform.stepfun.com", DocsURL: "https://platform.stepfun.com/docs"},
		{Code: "doubao", Name: "Doubao / Volcengine", BaseURL: "https://ark.cn-beijing.volces.com/api/v3", Protocol: "openai", DefaultModels: []string{"doubao-pro-32k"}, GetKeyURL: "https://console.volcengine.com/ark", DocsURL: "https://www.volcengine.com/docs/82379"},
	}
}

func (s *ProviderService) listPresets(w http.ResponseWriter, r *http.Request) {
	response.WriteOK(w, allPresets())
}

func (s *ProviderService) discoverModels(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	code := r.PathValue("code")
	var p data.Provider
	if err := s.DB.Where("provider_code = ? AND deleted = ?", code, false).First(&p).Error; err != nil {
		// allow discover by id
		if err2 := s.DB.First(&p, code).Error; err2 != nil || p.Deleted {
			response.WriteFail(w, 200, bizerr.NotFound, "Provider not found")
			return
		}
	}
	key := p.APIKey
	if key == "" {
		var pk data.ProviderAPIKey
		if err := s.DB.Where("provider_id = ? AND enabled = ?", p.ID, true).First(&pk).Error; err == nil {
			key = pk.KeyCipher
		}
	}
	var body struct {
		APIKey string `json:"apiKey"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.APIKey != "" {
		key = body.APIKey
	}
	if key == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "API key required (store a key or pass apiKey)")
		return
	}

	proto := p.Protocol
	if proto == "" {
		if p.ProviderCode == "anthropic" {
			proto = "anthropic"
		} else {
			proto = "openai"
		}
	}
	if proto == "anthropic" {
		// Anthropic has no /v1/models list equivalent used here; return seeded defaults.
		preset := findPreset(p.ProviderCode)
		response.WriteOK(w, map[string]interface{}{
			"provider": p.ProviderCode, "source": "preset", "models": preset.DefaultModels,
		})
		return
	}

	base := strings.TrimRight(p.BaseURL, "/")
	url := base + "/models"
	client := &http.Client{Timeout: 20 * time.Second}
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		response.WriteFail(w, 200, bizerr.ServiceUnavailable, err.Error())
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		response.WriteFail(w, 200, bizerr.ServiceUnavailable, fmt.Sprintf("upstream %d: %s", resp.StatusCode, truncateStr(string(raw), 200)))
		return
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	ids := []string{}
	if json.Unmarshal(raw, &parsed) == nil && len(parsed.Data) > 0 {
		for _, m := range parsed.Data {
			if m.ID != "" {
				ids = append(ids, m.ID)
			}
		}
	}
	response.WriteOK(w, map[string]interface{}{
		"provider": p.ProviderCode, "source": "upstream", "models": ids, "count": len(ids),
	})
}

func findPreset(code string) providerPreset {
	for _, p := range allPresets() {
		if p.Code == code {
			return p
		}
	}
	return providerPreset{Code: code, DefaultModels: []string{}}
}

func truncateStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
