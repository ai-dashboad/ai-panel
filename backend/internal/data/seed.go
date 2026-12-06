package data

import (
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

	if err := EnsureCatalog(db); err != nil {
		return err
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

	if err := EnsureRechargeCatalog(db); err != nil {
		return err
	}
	if err := EnsureDemoSeed(db); err != nil {
		return err
	}
	return nil
}

func intPtr(v int) *int { return &v }
