package data

import (
	"encoding/json"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func SeedIfEmpty(db *gorm.DB) error {
	var n int64
	db.Model(&User{}).Count(&n)
	if n == 0 {
		hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
		u := User{
			Username: "admin", Email: "admin@aipanel.local", PasswordHash: string(hash),
			DisplayName: "Admin", Role: "admin", Status: 1, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}
		if err := db.Create(&u).Error; err != nil {
			return err
		}
		db.Create(&BillingAccount{UserID: u.ID, Balance: 0, TotalGranted: 0, Currency: "USD", UpdatedAt: time.Now()})

		ehash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
		emp := User{
			Username: "employee", Email: "employee@aipanel.local", PasswordHash: string(ehash),
			DisplayName: "Demo Employee", Role: "employee", Status: 1, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}
		_ = db.Create(&emp).Error
		db.Create(&BillingAccount{UserID: emp.ID, Balance: 50, TotalGranted: 50, Currency: "USD", UpdatedAt: time.Now()})
	} else {
		// Existing DBs: AutoMigrate may have filled role=employee via column default.
		// Always force known admin usernames back to admin.
		db.Model(&User{}).Where("username IN ?", []string{"admin", "root"}).Update("role", "admin")
		db.Model(&User{}).Where("role = '' OR role IS NULL").Update("role", "employee")
	}

	var pool PoolAccount
	if err := db.First(&pool, 1).Error; err != nil {
		now := time.Now()
		var allocated float64
		_ = db.Model(&BillingAccount{}).Select("COALESCE(SUM(total_granted),0)").Scan(&allocated).Error
		if allocated == 0 {
			_ = db.Model(&BillingAccount{}).Select("COALESCE(SUM(balance),0)").Scan(&allocated).Error
		}
		budget := allocated
		if budget < 5000 {
			budget = 5000
		}
		_ = db.Create(&PoolAccount{
			ID: 1, TotalBudget: budget, Allocated: allocated, Consumed: 0, Currency: "USD", UpdatedAt: now,
		}).Error
		_ = db.Create(&QuotaLedger{
			Kind: "pool_topup", AdminID: 1, Amount: budget, BalanceAfter: budget - allocated,
			Note: "Initial model pool budget", CreatedAt: now,
		}).Error
	}
	// Admin personal wallet is not used for pool ops; keep as tracking only.
	db.Model(&BillingAccount{}).Where("user_id = (SELECT id FROM t_user WHERE username = ? LIMIT 1)", "admin").
		Updates(map[string]interface{}{"balance": 0, "updated_at": time.Now()})

	var alert AlertConfig
	if err := db.First(&alert, 1).Error; err != nil {
		_ = db.Create(&AlertConfig{
			ID: 1, Enabled: false, ProviderThreshold: 10, PoolThreshold: 100,
			EmployeeThreshold: 5, NotifyAdminsOnly: true, UpdatedAt: time.Now(),
		}).Error
	}

	db.Model(&Provider{}).Count(&n)
	if n == 0 {
		now := time.Now()
		providers := []Provider{
			{ProviderCode: "openai", ProviderName: "OpenAI", BaseURL: "https://api.openai.com/v1", Priority: 1, Enabled: true, HealthStatus: 1, CreatedAt: now, UpdatedAt: now},
			{ProviderCode: "anthropic", ProviderName: "Anthropic", BaseURL: "https://api.anthropic.com/v1", Priority: 2, Enabled: true, HealthStatus: 1, CreatedAt: now, UpdatedAt: now},
			{ProviderCode: "google", ProviderName: "Google AI", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai/", Priority: 3, Enabled: true, HealthStatus: 1, CreatedAt: now, UpdatedAt: now},
			{ProviderCode: "deepseek", ProviderName: "DeepSeek", BaseURL: "https://api.deepseek.com", Priority: 4, Enabled: true, HealthStatus: 1, CreatedAt: now, UpdatedAt: now},
			{ProviderCode: "moonshot", ProviderName: "Moonshot", BaseURL: "https://api.moonshot.cn/v1", Priority: 5, Enabled: true, HealthStatus: 1, CreatedAt: now, UpdatedAt: now},
			{ProviderCode: "zhipu", ProviderName: "Zhipu AI", BaseURL: "https://open.bigmodel.cn/api/paas/v4", Priority: 6, Enabled: true, HealthStatus: 1, CreatedAt: now, UpdatedAt: now},
			{ProviderCode: "qwen", ProviderName: "Qwen", BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", Priority: 7, Enabled: true, HealthStatus: 1, CreatedAt: now, UpdatedAt: now},
			{ProviderCode: "minimax", ProviderName: "MiniMax", BaseURL: "https://api.minimax.chat/v1", Priority: 8, Enabled: true, HealthStatus: 1, CreatedAt: now, UpdatedAt: now},
			{ProviderCode: "openrouter", ProviderName: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", Priority: 9, Enabled: true, HealthStatus: 1, CreatedAt: now, UpdatedAt: now},
		}
		if err := db.Create(&providers).Error; err != nil {
			return err
		}
	}

	db.Model(&Model{}).Count(&n)
	if n == 0 {
		now := time.Now()
		feat := func(v ...string) string { b, _ := json.Marshal(v); return string(b) }
		models := []Model{
			{ModelID: "gpt-4o", DisplayName: "GPT-4o", ProviderCode: "openai", ModelType: "CHAT", ContextWindow: intPtr(128000), MaxOutputTokens: intPtr(16384), InputPrice: 0.0025, OutputPrice: 0.01, FeaturesJSON: feat("vision", "function_calling"), FallbackJSON: "[]", Enabled: true, Description: "OpenAI flagship", CreatedAt: now, UpdatedAt: now},
			{ModelID: "gpt-4o-mini", DisplayName: "GPT-4o Mini", ProviderCode: "openai", ModelType: "CHAT", ContextWindow: intPtr(128000), MaxOutputTokens: intPtr(16384), InputPrice: 0.00015, OutputPrice: 0.0006, FeaturesJSON: feat("vision", "function_calling"), FallbackJSON: "[]", Enabled: true, CreatedAt: now, UpdatedAt: now},
			{ModelID: "o3-mini", DisplayName: "o3 Mini", ProviderCode: "openai", ModelType: "CHAT", ContextWindow: intPtr(200000), MaxOutputTokens: intPtr(100000), InputPrice: 0.0011, OutputPrice: 0.0044, FeaturesJSON: feat("reasoning"), FallbackJSON: "[]", Enabled: true, CreatedAt: now, UpdatedAt: now},
			{ModelID: "claude-sonnet-4", DisplayName: "Claude Sonnet 4", ProviderCode: "anthropic", ModelType: "CHAT", ContextWindow: intPtr(200000), MaxOutputTokens: intPtr(64000), InputPrice: 0.003, OutputPrice: 0.015, FeaturesJSON: feat("vision", "function_calling"), FallbackJSON: `["gpt-4o"]`, Enabled: true, CreatedAt: now, UpdatedAt: now},
			{ModelID: "claude-opus-4", DisplayName: "Claude Opus 4", ProviderCode: "anthropic", ModelType: "CHAT", ContextWindow: intPtr(200000), MaxOutputTokens: intPtr(32000), InputPrice: 0.015, OutputPrice: 0.075, FeaturesJSON: feat("vision", "function_calling"), FallbackJSON: "[]", Enabled: true, CreatedAt: now, UpdatedAt: now},
			{ModelID: "claude-3-5-sonnet-20241022", DisplayName: "Claude 3.5 Sonnet", ProviderCode: "anthropic", ModelType: "CHAT", ContextWindow: intPtr(200000), MaxOutputTokens: intPtr(8192), InputPrice: 0.003, OutputPrice: 0.015, FeaturesJSON: feat("vision", "function_calling"), FallbackJSON: `["gpt-4o"]`, Enabled: true, CreatedAt: now, UpdatedAt: now},
			{ModelID: "gemini-2.0-flash", DisplayName: "Gemini 2.0 Flash", ProviderCode: "google", ModelType: "CHAT", ContextWindow: intPtr(1048576), MaxOutputTokens: intPtr(8192), InputPrice: 0.0001, OutputPrice: 0.0004, FeaturesJSON: feat("vision", "function_calling"), FallbackJSON: "[]", Enabled: true, CreatedAt: now, UpdatedAt: now},
			{ModelID: "deepseek-chat", DisplayName: "DeepSeek Chat", ProviderCode: "deepseek", ModelType: "CHAT", ContextWindow: intPtr(64000), MaxOutputTokens: intPtr(8192), InputPrice: 0.00014, OutputPrice: 0.00028, FeaturesJSON: feat("function_calling"), FallbackJSON: "[]", Enabled: true, CreatedAt: now, UpdatedAt: now},
			{ModelID: "kimi-k2.5", DisplayName: "Kimi K2.5", ProviderCode: "moonshot", ModelType: "CHAT", ContextWindow: intPtr(131072), MaxOutputTokens: intPtr(8192), InputPrice: 0.002, OutputPrice: 0.008, FeaturesJSON: feat("function_calling"), FallbackJSON: "[]", Enabled: true, CreatedAt: now, UpdatedAt: now},
			{ModelID: "glm-4", DisplayName: "GLM-4", ProviderCode: "zhipu", ModelType: "CHAT", ContextWindow: intPtr(128000), MaxOutputTokens: intPtr(4096), InputPrice: 0.001, OutputPrice: 0.001, FeaturesJSON: feat("vision", "function_calling"), FallbackJSON: "[]", Enabled: true, CreatedAt: now, UpdatedAt: now},
			{ModelID: "qwen-plus", DisplayName: "Qwen Plus", ProviderCode: "qwen", ModelType: "CHAT", ContextWindow: intPtr(131072), MaxOutputTokens: intPtr(8192), InputPrice: 0.0008, OutputPrice: 0.002, FeaturesJSON: feat("function_calling"), FallbackJSON: "[]", Enabled: true, CreatedAt: now, UpdatedAt: now},
			{ModelID: "MiniMax-Text-01", DisplayName: "MiniMax Text 01", ProviderCode: "minimax", ModelType: "CHAT", ContextWindow: intPtr(1000000), MaxOutputTokens: intPtr(8192), InputPrice: 0.001, OutputPrice: 0.001, FeaturesJSON: feat("function_calling"), FallbackJSON: "[]", Enabled: true, CreatedAt: now, UpdatedAt: now},
			{ModelID: "openrouter/auto", DisplayName: "OpenRouter Auto", ProviderCode: "openrouter", ModelType: "CHAT", ContextWindow: intPtr(128000), MaxOutputTokens: intPtr(8192), InputPrice: 0.002, OutputPrice: 0.008, FeaturesJSON: feat("function_calling"), FallbackJSON: "[]", Enabled: true, CreatedAt: now, UpdatedAt: now},
		}
		if err := db.Create(&models).Error; err != nil {
			return err
		}
	}

	db.Model(&ModelGroup{}).Count(&n)
	if n == 0 {
		now := time.Now()
		groups := []ModelGroup{
			{GroupCode: "claude-official", GroupName: "Claude-Official-Main", PriceMultiplier: 1.5, Description: "Official Claude pool", Enabled: true, SortOrder: 10, CreatedAt: now, UpdatedAt: now},
			{GroupCode: "openai-main", GroupName: "OpenAI-Main", PriceMultiplier: 1.2, Description: "OpenAI pool", Enabled: true, SortOrder: 20, CreatedAt: now, UpdatedAt: now},
			{GroupCode: "domestic-agg", GroupName: "Domestic-Aggregation", PriceMultiplier: 0.3, Description: "Domestic aggregation", Enabled: true, SortOrder: 30, CreatedAt: now, UpdatedAt: now},
			{GroupCode: "gemini-main", GroupName: "Gemini-Main", PriceMultiplier: 1.1, Description: "Gemini pool", Enabled: true, SortOrder: 40, CreatedAt: now, UpdatedAt: now},
			{GroupCode: "welfare", GroupName: "Welfare-Pool", PriceMultiplier: 0.07, Description: "Welfare pool", Enabled: true, SortOrder: 50, CreatedAt: now, UpdatedAt: now},
		}
		if err := db.Create(&groups).Error; err != nil {
			return err
		}
		codeToID := map[string]int64{}
		for _, g := range groups {
			var row ModelGroup
			db.Where("group_code = ?", g.GroupCode).First(&row)
			codeToID[g.GroupCode] = row.ID
		}
		members := []ModelGroupMember{
			{GroupID: codeToID["claude-official"], ModelID: "claude-sonnet-4", CreatedAt: now},
			{GroupID: codeToID["claude-official"], ModelID: "claude-opus-4", CreatedAt: now},
			{GroupID: codeToID["claude-official"], ModelID: "claude-3-5-sonnet-20241022", CreatedAt: now},
			{GroupID: codeToID["openai-main"], ModelID: "gpt-4o", CreatedAt: now},
			{GroupID: codeToID["openai-main"], ModelID: "gpt-4o-mini", CreatedAt: now},
			{GroupID: codeToID["openai-main"], ModelID: "o3-mini", CreatedAt: now},
			{GroupID: codeToID["domestic-agg"], ModelID: "deepseek-chat", CreatedAt: now},
			{GroupID: codeToID["domestic-agg"], ModelID: "kimi-k2.5", CreatedAt: now},
			{GroupID: codeToID["domestic-agg"], ModelID: "glm-4", CreatedAt: now},
			{GroupID: codeToID["domestic-agg"], ModelID: "qwen-plus", CreatedAt: now},
			{GroupID: codeToID["domestic-agg"], ModelID: "MiniMax-Text-01", CreatedAt: now},
			{GroupID: codeToID["gemini-main"], ModelID: "gemini-2.0-flash", CreatedAt: now},
			{GroupID: codeToID["welfare"], ModelID: "gpt-4o-mini", CreatedAt: now},
			{GroupID: codeToID["welfare"], ModelID: "deepseek-chat", CreatedAt: now},
			{GroupID: codeToID["welfare"], ModelID: "openrouter/auto", CreatedAt: now},
		}
		_ = db.Create(&members).Error
	}

	var rc RoutingConfig
	if err := db.First(&rc, 1).Error; err != nil {
		_ = db.Create(&RoutingConfig{
			ID: 1, Mode: "direct", DefaultProvider: "openai", DefaultGroupCode: "openai-main",
			FailoverJSON: `["openai","anthropic","deepseek"]`, UpdatedAt: time.Now(),
		}).Error
	}

	db.Model(&MCPServer{}).Count(&n)
	if n == 0 {
		now := time.Now()
		_ = db.Create(&[]MCPServer{
			{Name: "filesystem", Transport: "stdio", Command: "npx", ArgsJSON: `["-y","@modelcontextprotocol/server-filesystem","/tmp"]`, Description: "Local filesystem MCP", Enabled: true, CreatedAt: now, UpdatedAt: now},
			{Name: "fetch", Transport: "stdio", Command: "uvx", ArgsJSON: `["mcp-server-fetch"]`, Description: "HTTP fetch MCP", Enabled: false, CreatedAt: now, UpdatedAt: now},
		}).Error
	}

	db.Model(&Skill{}).Count(&n)
	if n == 0 {
		now := time.Now()
		_ = db.Create(&[]Skill{
			{Name: "code-review", Content: "Review diffs for bugs, security, and clarity. Prefer actionable comments.", TagsJSON: `["code","review"]`, Enabled: true, CreatedAt: now, UpdatedAt: now},
			{Name: "api-design", Content: "Design REST APIs with clear resources, status codes, and versioning.", TagsJSON: `["api"]`, Enabled: true, CreatedAt: now, UpdatedAt: now},
		}).Error
	}

	db.Model(&Prompt{}).Count(&n)
	if n == 0 {
		now := time.Now()
		_ = db.Create(&[]Prompt{
			{Name: "system-default", Body: "You are a helpful assistant for the AI Panel gateway console.", VariablesJSON: `[]`, ToolScope: "all", Enabled: true, CreatedAt: now, UpdatedAt: now},
			{Name: "reseller-pitch", Body: "Explain model group {{group}} pricing with multiplier {{multiplier}} to an enterprise buyer.", VariablesJSON: `["group","multiplier"]`, ToolScope: "all", Enabled: true, CreatedAt: now, UpdatedAt: now},
		}).Error
	}

	db.Model(&Session{}).Count(&n)
	if n == 0 {
		now := time.Now()
		sess := Session{Title: "Welcome session", Source: "manual", ModelID: "gpt-4o", MetaJSON: `{}`, CreatedAt: now, UpdatedAt: now}
		if err := db.Create(&sess).Error; err == nil {
			_ = db.Create(&[]SessionTurn{
				{SessionID: sess.ID, Role: "user", Content: "List available providers.", Seq: 1, CreatedAt: now},
				{SessionID: sess.ID, Role: "assistant", Content: "Providers are managed under Providers with Direct / Routing / Aggregation modes.", Seq: 2, CreatedAt: now},
			}).Error
		}
	}

	db.Model(&PlatformConfig{}).Count(&n)
	if n == 0 {
		now := time.Now()
		_ = db.Create(&PlatformConfig{
			Platform: "manual", Name: "Manual / Custom",
			WebhookURL: "https://ai.dtok.io/api/v1/webhooks/manual",
			DeliveryTemplate: "您的 API Key：{api_key}\nAPI 地址：{api_base}",
			AutoCreateUser: true, AutoDelivery: false, Enabled: true,
			CreatedAt: now, UpdatedAt: now,
		}).Error
	}
	return nil
}

func intPtr(v int) *int { return &v }
