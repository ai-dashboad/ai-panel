package data

import (
	"context"
	"encoding/json"
	"time"

	"gorm.io/gorm"
)

type catalogModel struct {
	ModelID, DisplayName, Provider, Group string
	Ctx, MaxOut                           int
	InPrice, OutPrice                     float64
	CacheRead, CacheWrite                 float64
	OffPeakIn, OffPeakOut                 float64
	Peak                                  bool
	Currency                              string // USD | CNY
	Endpoint                              string // chat | image | video | embedding
	Protocols                             []string
	Features                              []string
	Desc                                  string
}

// EnsureCatalog upserts V005-aligned providers, models, groups, members, and labels.
// Safe to run on every boot so existing DBs catch up to the full catalog. It holds the
// cluster-wide "seed" lock so concurrent callers (several instances, or the admin "refresh"
// endpoint racing a boot) cannot insert the same row twice.
func EnsureCatalog(db *gorm.DB) error {
	return WithLock(context.Background(), db, "seed", 0, func() error { return ensureCatalog(db) })
}

// ensureCatalog is EnsureCatalog without the lock (the caller already holds it).
func ensureCatalog(db *gorm.DB) error {
	now := time.Now()
	providers := []Provider{
		{ProviderCode: "openai", ProviderName: "OpenAI", BaseURL: "https://api.openai.com/v1", Protocol: "openai", Priority: 1, Enabled: true, HealthStatus: 1},
		{ProviderCode: "azure", ProviderName: "Azure OpenAI", BaseURL: "https://YOUR_RESOURCE.openai.azure.com", Protocol: "openai", Priority: 15, Enabled: true, HealthStatus: 1},
		{ProviderCode: "anthropic", ProviderName: "Anthropic", BaseURL: "https://api.anthropic.com", Protocol: "anthropic", Priority: 2, Enabled: true, HealthStatus: 1},
		{ProviderCode: "google", ProviderName: "Google AI", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai/", Protocol: "openai", Priority: 3, Enabled: true, HealthStatus: 1},
		{ProviderCode: "deepseek", ProviderName: "DeepSeek", BaseURL: "https://api.deepseek.com", Protocol: "openai", Priority: 4, Enabled: true, HealthStatus: 1},
		{ProviderCode: "moonshot", ProviderName: "Moonshot", BaseURL: "https://api.moonshot.cn/v1", Protocol: "openai", Priority: 5, Enabled: true, HealthStatus: 1},
		{ProviderCode: "zhipu", ProviderName: "Zhipu AI", BaseURL: "https://open.bigmodel.cn/api/paas/v4", Protocol: "openai", Priority: 6, Enabled: true, HealthStatus: 1},
		{ProviderCode: "qwen", ProviderName: "Qwen", BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", Protocol: "openai", Priority: 7, Enabled: true, HealthStatus: 1},
		{ProviderCode: "minimax", ProviderName: "MiniMax", BaseURL: "https://api.minimax.chat/v1", Protocol: "openai", Priority: 90, Enabled: true, HealthStatus: 1},
		{ProviderCode: "openrouter", ProviderName: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", Protocol: "openai", Priority: 100, Enabled: true, HealthStatus: 1},
		{ProviderCode: "siliconflow", ProviderName: "SiliconFlow", BaseURL: "https://api.siliconflow.cn/v1", Protocol: "openai", Priority: 110, Enabled: true, HealthStatus: 1},
		{ProviderCode: "stepfun", ProviderName: "StepFun", BaseURL: "https://api.stepfun.com/v1", Protocol: "openai", Priority: 120, Enabled: true, HealthStatus: 1},
		{ProviderCode: "doubao", ProviderName: "Doubao / Volcengine", BaseURL: "https://ark.cn-beijing.volces.com/api/v3", Protocol: "openai", Priority: 130, Enabled: true, HealthStatus: 1},
		{ProviderCode: "kling", ProviderName: "Kling", BaseURL: "https://api.klingai.com/v1", Protocol: "openai", Priority: 140, Enabled: true, HealthStatus: 1},
		{ProviderCode: "vidu", ProviderName: "Vidu", BaseURL: "https://api.vidu.com/v1", Protocol: "openai", Priority: 150, Enabled: true, HealthStatus: 1},
	}
	for _, p := range providers {
		var existing Provider
		if err := db.Where("provider_code = ?", p.ProviderCode).First(&existing).Error; err != nil {
			p.CreatedAt, p.UpdatedAt = now, now
			if err := db.Create(&p).Error; err != nil {
				return err
			}
			continue
		}
		updates := map[string]interface{}{
			"provider_name": p.ProviderName, "base_url": p.BaseURL, "protocol": p.Protocol,
			"priority": p.Priority, "updated_at": now, "deleted": false,
		}
		if existing.Protocol == "" {
			updates["protocol"] = p.Protocol
		}
		_ = db.Model(&existing).Updates(updates).Error
	}

	feat := func(v ...string) string { b, _ := json.Marshal(v); return string(b) }
	cm := func(id, name, provider string, in, out float64, group string, ctx, maxOut int, features []string, desc string) catalogModel {
		if maxOut == 0 {
			maxOut = 8192
		}
		if ctx == 0 {
			ctx = 128000
		}
		if features == nil {
			features = []string{"function_calling"}
		}
		protos := []string{"openai"}
		if provider == "anthropic" {
			protos = []string{"anthropic"}
		}
		return catalogModel{
			ModelID: id, DisplayName: name, Provider: provider, Group: group,
			Ctx: ctx, MaxOut: maxOut, InPrice: in, OutPrice: out,
			Currency: "USD", Endpoint: "chat", Protocols: protos, Features: features, Desc: desc,
		}
	}
	cnyPeak := func(id, name, provider string, in, out, offIn, offOut, cacheR, cacheW float64, group string, ctx int, desc string) catalogModel {
		m := cm(id, name, provider, in, out, group, ctx, 8192, []string{"function_calling"}, desc)
		m.Currency = "CNY"
		m.Peak = true
		m.OffPeakIn, m.OffPeakOut = offIn, offOut
		m.CacheRead, m.CacheWrite = cacheR, cacheW
		m.Protocols = []string{"openai", "anthropic"}
		return m
	}
	catalog := []catalogModel{
		cm("gpt-4o", "GPT-4o", "openai", 0.0025, 0.01, "openai-main", 128000, 16384, []string{"vision", "function_calling"}, "OpenAI flagship multimodal"),
		cm("gpt-4o-mini", "GPT-4o Mini", "openai", 0.00015, 0.0006, "openai-main", 128000, 16384, []string{"vision", "function_calling"}, "Cost-efficient GPT-4o"),
		cm("gpt-4-turbo", "GPT-4 Turbo", "openai", 0.01, 0.03, "openai-main", 128000, 4096, []string{"vision", "function_calling"}, "GPT-4 Turbo"),
		cm("gpt-4.1", "GPT-4.1", "openai", 0.002, 0.008, "openai-main", 1047576, 32768, []string{"vision", "function_calling"}, "GPT-4.1"),
		cm("o1", "o1", "openai", 0.015, 0.06, "openai-main", 200000, 100000, []string{"reasoning"}, "OpenAI o1 reasoning"),
		cm("o1-mini", "o1 Mini", "openai", 0.003, 0.012, "openai-main", 128000, 65536, []string{"reasoning"}, "OpenAI o1 mini"),
		cm("o3-mini", "o3 Mini", "openai", 0.0011, 0.0044, "openai-main", 200000, 100000, []string{"reasoning"}, "OpenAI o3 mini"),
		cm("claude-opus-4", "Claude Opus 4", "anthropic", 0.015, 0.075, "claude-official", 200000, 32000, []string{"vision", "function_calling"}, "Claude Opus 4"),
		cm("claude-opus-4-1", "Claude Opus 4.1", "anthropic", 0.015, 0.075, "claude-official", 200000, 32000, []string{"vision", "function_calling"}, "Claude Opus 4.1"),
		cm("claude-sonnet-4", "Claude Sonnet 4", "anthropic", 0.003, 0.015, "claude-official", 200000, 64000, []string{"vision", "function_calling"}, "Claude Sonnet 4"),
		cm("claude-sonnet-4-5", "Claude Sonnet 4.5", "anthropic", 0.003, 0.015, "claude-official", 200000, 64000, []string{"vision", "function_calling"}, "Claude Sonnet 4.5"),
		cm("claude-3-5-sonnet-20241022", "Claude 3.5 Sonnet", "anthropic", 0.003, 0.015, "claude-official", 200000, 8192, []string{"vision", "function_calling"}, "Claude 3.5 Sonnet"),
		cm("claude-3-5-haiku-20241022", "Claude 3.5 Haiku", "anthropic", 0.0008, 0.004, "claude-official", 200000, 8192, []string{"vision", "function_calling"}, "Claude 3.5 Haiku"),
		cm("claude-3-opus-20240229", "Claude 3 Opus", "anthropic", 0.015, 0.075, "claude-official", 200000, 4096, []string{"vision"}, "Claude 3 Opus"),
		cm("claude-3-haiku-20240307", "Claude 3 Haiku", "anthropic", 0.00025, 0.00125, "claude-official", 200000, 4096, []string{"vision"}, "Claude 3 Haiku"),
		cm("gemini-2.0-flash", "Gemini 2.0 Flash", "google", 0.0001, 0.0004, "gemini-main", 1048576, 8192, []string{"vision", "function_calling"}, "Gemini 2.0 Flash"),
		cm("gemini-1.5-pro", "Gemini 1.5 Pro", "google", 0.00125, 0.005, "gemini-main", 2097152, 8192, []string{"vision", "function_calling"}, "Gemini 1.5 Pro"),
		cm("gemini-1.5-flash", "Gemini 1.5 Flash", "google", 0.000075, 0.0003, "gemini-main", 1048576, 8192, []string{"vision", "function_calling"}, "Gemini 1.5 Flash"),
		cm("deepseek-chat", "DeepSeek Chat", "deepseek", 0.00014, 0.00028, "domestic-agg", 64000, 8192, []string{"function_calling"}, "DeepSeek V3 chat"),
		cm("deepseek-reasoner", "DeepSeek Reasoner", "deepseek", 0.00055, 0.00219, "domestic-agg", 64000, 8192, []string{"reasoning"}, "DeepSeek R1"),
		cm("deepseek-coder", "DeepSeek Coder", "deepseek", 0.00014, 0.00028, "domestic-agg", 64000, 8192, []string{"function_calling"}, "DeepSeek Coder"),
		cm("moonshot-v1-8k", "Moonshot v1 8K", "moonshot", 0.012, 0.012, "domestic-agg", 8000, 4096, []string{}, "Kimi 8K"),
		cm("moonshot-v1-32k", "Moonshot v1 32K", "moonshot", 0.024, 0.024, "domestic-agg", 32000, 4096, []string{}, "Kimi 32K"),
		cm("moonshot-v1-128k", "Moonshot v1 128K", "moonshot", 0.06, 0.06, "domestic-agg", 128000, 4096, []string{}, "Kimi 128K"),
		cm("kimi-k2.5", "Kimi K2.5", "moonshot", 0.002, 0.008, "domestic-agg", 131072, 8192, []string{"function_calling"}, "Kimi K2.5"),
		cm("glm-4", "GLM-4", "zhipu", 0.001, 0.001, "domestic-agg", 128000, 4096, []string{"vision", "function_calling"}, "Zhipu GLM-4"),
		cm("glm-4-flash", "GLM-4 Flash", "zhipu", 0.0001, 0.0001, "domestic-agg", 128000, 4096, []string{"function_calling"}, "Zhipu GLM-4 Flash"),
		cm("glm-4-plus", "GLM-4 Plus", "zhipu", 0.005, 0.005, "domestic-agg", 128000, 4096, []string{"vision", "function_calling"}, "Zhipu GLM-4 Plus"),
		cm("qwen-turbo", "Qwen Turbo", "qwen", 0.0003, 0.0006, "domestic-agg", 131072, 8192, []string{"function_calling"}, "Qwen Turbo"),
		cm("qwen-plus", "Qwen Plus", "qwen", 0.0008, 0.002, "domestic-agg", 131072, 8192, []string{"function_calling"}, "Qwen Plus"),
		cm("qwen-max", "Qwen Max", "qwen", 0.002, 0.006, "domestic-agg", 32768, 8192, []string{"function_calling"}, "Qwen Max"),
		cm("qwen-coder-plus", "Qwen Coder Plus", "qwen", 0.0008, 0.002, "domestic-agg", 131072, 8192, []string{"function_calling"}, "Qwen Coder"),
		cm("MiniMax-Text-01", "MiniMax Text 01", "minimax", 0.001, 0.001, "domestic-agg", 1000000, 8192, []string{"function_calling"}, "MiniMax Text"),
		cm("abab6.5s-chat", "ABAB 6.5s", "minimax", 0.001, 0.001, "domestic-agg", 245760, 8192, []string{}, "MiniMax ABAB 6.5s"),
		cm("openrouter/auto", "OpenRouter Auto", "openrouter", 0.002, 0.008, "welfare", 128000, 8192, []string{"function_calling"}, "OpenRouter auto router"),
		cm("deepseek-ai/DeepSeek-V3", "DeepSeek V3 (SiliconFlow)", "siliconflow", 0.00014, 0.00028, "domestic-agg", 64000, 8192, []string{"function_calling"}, "SiliconFlow DeepSeek V3"),
		cm("step-2-16k", "Step-2 16K", "stepfun", 0.0038, 0.0038, "domestic-agg", 16000, 4096, []string{}, "StepFun Step-2"),
		cm("doubao-pro-32k", "Doubao Pro 32K", "doubao", 0.0008, 0.002, "domestic-agg", 32000, 4096, []string{"function_calling"}, "Volcengine Doubao Pro"),
		// Peak/off-peak domestic (CNY per 1K, aligned with marketplace-style billing)
		cnyPeak("deepseek-v4.1-flash", "DeepSeek V4.1 Flash", "deepseek", 0.0013, 0.0052, 0.00065, 0.0026, 0.000026, 0.0013, "domestic-agg", 1050000, "峰谷价 · OpenAI/Anthropic 双协议"),
		cnyPeak("deepseek-v4-pro-0813", "DeepSeek V4 Pro (0813)", "deepseek", 0.0063, 0.0189, 0.00315, 0.00945, 0.00021, 0.0063, "domestic-agg", 1050000, "峰谷价 · 双协议"),
		func() catalogModel {
			m := cm("glm-5.3", "GLM-5.3", "zhipu", 0.006, 0.021, "domestic-agg", 1050000, 8192, []string{"function_calling"}, "智谱 GLM-5.3 双协议")
			m.Currency, m.CacheRead, m.CacheWrite = "CNY", 0.0015, 0.006
			m.Protocols = []string{"openai", "anthropic"}
			return m
		}(),
		func() catalogModel {
			m := cm("kimi-k3", "Kimi K3", "moonshot", 0.015, 0.075, "domestic-agg", 1050000, 8192, []string{"function_calling"}, "Kimi K3 双协议")
			m.Currency, m.CacheRead, m.CacheWrite = "CNY", 0.0015, 0.015
			m.Protocols = []string{"openai", "anthropic"}
			return m
		}(),
		func() catalogModel {
			m := cm("minimax-m4", "MiniMax M4", "minimax", 0.0025, 0.01, "domestic-agg", 1000000, 8192, []string{"function_calling"}, "MiniMax M4 双协议")
			m.Currency, m.CacheRead, m.CacheWrite = "CNY", 0.00015, 0.0025
			m.Protocols = []string{"openai", "anthropic"}
			return m
		}(),
		func() catalogModel {
			m := cm("text-embedding-3-small", "Text Embedding 3 Small", "openai", 0.00002, 0, "openai-main", 8191, 0, []string{"embedding"}, "OpenAI embeddings")
			m.Endpoint = "embedding"
			m.Protocols = []string{"openai"}
			return m
		}(),
		func() catalogModel {
			m := cm("seedream-image-v5.5", "Seedream 5.5 图像生成", "doubao", 0.005, 0.005, "domestic-agg", 0, 0, []string{"image"}, "图像生成 · WAND / images")
			m.Currency, m.Endpoint = "CNY", "image"
			m.Protocols = []string{"wand", "openai"}
			return m
		}(),
		func() catalogModel {
			m := cm("kling-image-v4", "可灵 Image v4", "kling", 0.005, 0.005, "domestic-agg", 0, 0, []string{"image"}, "可灵图像 · WAND")
			m.Currency, m.Endpoint = "CNY", "image"
			m.Protocols = []string{"wand"}
			return m
		}(),
		func() catalogModel {
			m := cm("kling-video-v4", "可灵 Video v4", "kling", 0.005, 0.005, "domestic-agg", 0, 0, []string{"video"}, "可灵视频 · WAND")
			m.Currency, m.Endpoint = "CNY", "video"
			m.Protocols = []string{"wand"}
			return m
		}(),
		func() catalogModel {
			m := cm("vidu-video-q4-preview", "Vidu Q4 Preview", "vidu", 0.005, 0.005, "domestic-agg", 0, 0, []string{"video"}, "Vidu 视频 · WAND")
			m.Currency, m.Endpoint = "CNY", "video"
			m.Protocols = []string{"wand"}
			return m
		}(),
	}

	for _, c := range catalog {
		var existing Model
		fallback := "[]"
		if c.Provider == "anthropic" {
			fallback = `["gpt-4o"]`
		}
		mt := "CHAT"
		switch c.Endpoint {
		case "image":
			mt = "IMAGE"
		case "video":
			mt = "VIDEO"
		case "embedding":
			mt = "EMBEDDING"
		}
		if c.Endpoint == "" {
			c.Endpoint = "chat"
		}
		if c.Currency == "" {
			c.Currency = "USD"
		}
		if len(c.Protocols) == 0 {
			c.Protocols = []string{"openai"}
		}
		protoJSON := feat(c.Protocols...)
		row := Model{
			ModelID: c.ModelID, DisplayName: c.DisplayName, ProviderCode: c.Provider, ModelType: mt,
			EndpointType: c.Endpoint, ContextWindow: intPtr(c.Ctx), MaxOutputTokens: intPtr(c.MaxOut),
			InputPrice: c.InPrice, OutputPrice: c.OutPrice,
			CacheReadPrice: c.CacheRead, CacheWritePrice: c.CacheWrite,
			OffPeakInputPrice: c.OffPeakIn, OffPeakOutputPrice: c.OffPeakOut, PeakEnabled: c.Peak,
			Currency: c.Currency, ProtocolsJSON: protoJSON, FeaturesJSON: feat(c.Features...),
			FallbackJSON: fallback, Enabled: true, Description: c.Desc, CreatedAt: now, UpdatedAt: now,
		}
		if err := db.Where("model_id = ?", c.ModelID).First(&existing).Error; err != nil {
			if err := db.Create(&row).Error; err != nil {
				return err
			}
		} else {
			_ = db.Model(&existing).Updates(map[string]interface{}{
				"display_name": c.DisplayName, "provider_code": c.Provider, "model_type": mt,
				"endpoint_type": c.Endpoint, "context_window": c.Ctx, "max_output_tokens": c.MaxOut,
				"input_price": c.InPrice, "output_price": c.OutPrice,
				"cache_read_price": c.CacheRead, "cache_write_price": c.CacheWrite,
				"off_peak_input_price": c.OffPeakIn, "off_peak_output_price": c.OffPeakOut,
				"peak_enabled": c.Peak, "currency": c.Currency, "protocols_json": protoJSON,
				"features": feat(c.Features...), "description": c.Desc,
				"enabled": true, "deleted": false, "updated_at": now,
			}).Error
		}
		labels := []string{c.Endpoint, c.Provider}
		if c.Peak {
			labels = append(labels, "peak")
		}
		for _, label := range labels {
			var n int64
			db.Model(&ModelLabel{}).Where("model_id = ? AND label = ?", c.ModelID, label).Count(&n)
			if n == 0 {
				_ = db.Create(&ModelLabel{ModelID: c.ModelID, Label: label, CreatedAt: now}).Error
			}
		}
	}

	groups := []ModelGroup{
		{GroupCode: "claude-official", GroupName: "Claude-Official-Main", PriceMultiplier: 1.5, Description: "Official Claude pool for internal premium use", Enabled: true, SortOrder: 10},
		{GroupCode: "openai-main", GroupName: "OpenAI-Main", PriceMultiplier: 1.2, Description: "OpenAI / Azure pool", Enabled: true, SortOrder: 20},
		{GroupCode: "domestic-agg", GroupName: "Domestic-Aggregation", PriceMultiplier: 0.3, Description: "DeepSeek / Kimi / GLM / Qwen aggregation", Enabled: true, SortOrder: 30},
		{GroupCode: "gemini-main", GroupName: "Gemini-Main", PriceMultiplier: 1.1, Description: "Google Gemini pool", Enabled: true, SortOrder: 40},
		{GroupCode: "welfare", GroupName: "Welfare-Pool", PriceMultiplier: 0.07, Description: "Low-cost welfare pool for light usage", Enabled: true, SortOrder: 50},
	}
	codeToID := map[string]int64{}
	for _, g := range groups {
		var existing ModelGroup
		if err := db.Where("group_code = ?", g.GroupCode).First(&existing).Error; err != nil {
			g.CreatedAt, g.UpdatedAt = now, now
			if err := db.Create(&g).Error; err != nil {
				return err
			}
			codeToID[g.GroupCode] = g.ID
		} else {
			_ = db.Model(&existing).Updates(map[string]interface{}{
				"group_name": g.GroupName, "price_multiplier": g.PriceMultiplier, "description": g.Description,
				"enabled": true, "sort_order": g.SortOrder, "deleted": false, "updated_at": now,
			}).Error
			codeToID[g.GroupCode] = existing.ID
		}
	}

	welfareExtra := map[string]bool{"gpt-4o-mini": true, "glm-4-flash": true, "qwen-turbo": true, "deepseek-chat": true, "openrouter/auto": true}
	for _, c := range catalog {
		gid := codeToID[c.Group]
		if gid == 0 {
			continue
		}
		ensureMember(db, gid, c.ModelID, now)
		if welfareExtra[c.ModelID] {
			ensureMember(db, codeToID["welfare"], c.ModelID, now)
		}
	}
	return nil
}

func ensureMember(db *gorm.DB, groupID int64, modelID string, now time.Time) {
	var n int64
	db.Model(&ModelGroupMember{}).Where("group_id = ? AND model_id = ?", groupID, modelID).Count(&n)
	if n == 0 {
		_ = db.Create(&ModelGroupMember{GroupID: groupID, ModelID: modelID, CreatedAt: now}).Error
	}
}
