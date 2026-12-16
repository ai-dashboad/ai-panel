package data

import "time"

type User struct {
	ID           int64  `gorm:"primaryKey"`
	Username     string `gorm:"uniqueIndex;size:64;not null"`
	Email        string `gorm:"uniqueIndex;size:128;not null"`
	PasswordHash string `gorm:"size:255;not null"`
	DisplayName  string `gorm:"size:128"`
	Role         string `gorm:"size:32;not null;default:employee;index"` // admin | employee
	// Language: BCP-47-ish UI preference (en | zh-CN | ja). Empty = client uses browser default.
	Language string `gorm:"size:16"`
	Timezone string `gorm:"size:64"`
	Status   int    `gorm:"default:1"`
	// MustChangePassword is set when an administrator reset the password: the console asks the user to
	// choose their own right after sign-in. It is a prompt, not a hard gate (sessions are stateless).
	MustChangePassword bool `gorm:"not null;default:false"`
	// TokenVersion is embedded in session JWTs. Bump on password change/reset, MFA clear, or admin
	// reset so previously issued tokens fail middleware checks immediately.
	TokenVersion int `gorm:"not null;default:0"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (User) TableName() string { return "t_user" }

type APIKey struct {
	ID                  int64  `gorm:"primaryKey"`
	UserID              int64  `gorm:"index;not null"`
	KeyID               string `gorm:"uniqueIndex;size:32;not null"`
	KeyHash             string `gorm:"uniqueIndex;size:128;not null"`
	KeyPrefix           string `gorm:"size:32;not null"`
	Name                string `gorm:"size:100;not null"`
	Description         string `gorm:"size:500"`
	Status              int    `gorm:"default:1"`
	AllowedModelsJSON   string `gorm:"column:allowed_models;type:text"`
	RateLimitOverride   *int
	TPMLimitOverride    *int `gorm:"column:tpm_limit_override"`   // tokens/min; nil or <=0 = gateway default
	ConcurrencyOverride *int `gorm:"column:concurrency_override"` // max in-flight; nil or <=0 = gateway default
	ExpiresAt           *time.Time
	LastUsedAt          *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
	Deleted             bool `gorm:"default:false"`
}

func (APIKey) TableName() string { return "t_api_key" }

type Provider struct {
	ID                 int64  `gorm:"primaryKey"`
	ProviderCode       string `gorm:"uniqueIndex;size:64;not null"`
	ProviderName       string `gorm:"size:128;not null"`
	BaseURL            string `gorm:"size:512;not null"`
	APIKey             string `gorm:"size:512"`
	Protocol           string `gorm:"size:32;default:openai"` // openai | anthropic | responses
	Priority           int    `gorm:"default:0"`
	RateLimitPerMinute *int
	Timeout            *int
	Enabled            bool `gorm:"default:true"`
	HealthStatus       int  `gorm:"default:0"` // 0 unknown | 1 up | 2 down (see docs/CHANNELS.md)
	HealthCheckedAt    *time.Time
	HealthError        string `gorm:"size:128"` // error class only, never a secret
	ConfigJSON         string `gorm:"type:text"`
	CreatedAt          time.Time
	UpdatedAt          time.Time
	Deleted            bool `gorm:"default:false"`
}

func (Provider) TableName() string { return "t_provider" }

type Model struct {
	ID                 int64  `gorm:"primaryKey"`
	ModelID            string `gorm:"uniqueIndex;size:128;not null"`
	DisplayName        string `gorm:"size:128;not null"`
	ProviderCode       string `gorm:"index;size:64;not null"`
	ModelType          string `gorm:"size:32;not null"`     // CHAT | IMAGE | VIDEO | EMBEDDING
	EndpointType       string `gorm:"size:32;default:chat"` // chat | image | video | embedding
	ContextWindow      *int
	MaxOutputTokens    *int
	InputPrice         float64 `gorm:"not null"` // peak / normal input per 1K
	OutputPrice        float64 `gorm:"not null"`
	CacheReadPrice     float64 `gorm:"default:0"`
	CacheWritePrice    float64 `gorm:"default:0"`
	OffPeakInputPrice  float64 `gorm:"default:0"`
	OffPeakOutputPrice float64 `gorm:"default:0"`
	PeakEnabled        bool    `gorm:"default:false"`
	Currency           string  `gorm:"size:8;default:USD"` // USD | CNY
	ProtocolsJSON      string  `gorm:"type:text"`          // ["openai","anthropic","wand"]
	FeaturesJSON       string  `gorm:"column:features;type:text"`
	FallbackJSON       string  `gorm:"column:fallback_chain;type:text"`
	Enabled            bool    `gorm:"default:true"`
	Deprecated         bool    `gorm:"default:false"`
	Description        string  `gorm:"type:text"`
	CreatedAt          time.Time
	UpdatedAt          time.Time
	Deleted            bool `gorm:"default:false"`
}

func (Model) TableName() string { return "t_model" }

type ModelGroup struct {
	ID              int64   `gorm:"primaryKey"`
	GroupCode       string  `gorm:"uniqueIndex;size:64;not null"`
	GroupName       string  `gorm:"size:128;not null"`
	PriceMultiplier float64 `gorm:"default:1"`
	Description     string  `gorm:"size:512"`
	Enabled         bool    `gorm:"default:true"`
	SortOrder       int     `gorm:"default:100"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Deleted         bool `gorm:"default:false"`
}

func (ModelGroup) TableName() string { return "t_model_group" }

type ModelGroupMember struct {
	ID        int64  `gorm:"primaryKey"`
	GroupID   int64  `gorm:"index;not null"`
	ModelID   string `gorm:"index;size:128;not null"`
	CreatedAt time.Time
}

func (ModelGroupMember) TableName() string { return "t_model_group_member" }

type ModelLabel struct {
	ID        int64  `gorm:"primaryKey"`
	ModelID   string `gorm:"uniqueIndex:uk_model_label;size:128;not null"`
	Label     string `gorm:"uniqueIndex:uk_model_label;size:64;not null"`
	CreatedAt time.Time
}

func (ModelLabel) TableName() string { return "t_model_label" }

type BillingAccount struct {
	ID           int64   `gorm:"primaryKey"`
	UserID       int64   `gorm:"uniqueIndex;not null"`
	Balance      float64 `gorm:"default:0"` // employee allocated remaining quota (USD)
	TotalGranted float64 `gorm:"default:0"` // cumulative allocations
	TotalSpent   float64 `gorm:"default:0"` // cumulative spend
	// BillingRate multiplies listed model cost when charging the employee (e.g. 2 = burn quota 2× faster).
	// Displayed costs use the marked-up amount; pool consumed still tracks pre-rate cost basis.
	BillingRate float64 `gorm:"default:1"`
	Currency    string  `gorm:"size:8;default:USD"`
	UpdatedAt   time.Time
}

func (BillingAccount) TableName() string { return "t_billing_account" }

type BillingRecord struct {
	ID           int64  `gorm:"primaryKey"`
	UserID       int64  `gorm:"index;not null"`
	APIKeyID     string `gorm:"size:32"`
	ModelID      string `gorm:"size:128"`
	ProviderCode string `gorm:"size:64"`
	InputTokens  int64
	OutputTokens int64
	Cost         float64   // amount charged to employee (includes billing rate)
	CostBasis    float64   // pre-rate model cost
	BillingRate  float64   // rate applied at charge time
	RequestID    string    `gorm:"size:64"`
	CreatedAt    time.Time `gorm:"index"`
}

func (BillingRecord) TableName() string { return "t_billing_record" }

// PoolAccount is the admin-managed model-pool budget (singleton id=1).
type PoolAccount struct {
	ID          int64   `gorm:"primaryKey"`
	TotalBudget float64 `gorm:"default:0"` // total pool budget set by admin
	Allocated   float64 `gorm:"default:0"` // sum granted to employees
	Consumed    float64 `gorm:"default:0"` // sum spent by employees
	Currency    string  `gorm:"size:8;default:USD"`
	UpdatedAt   time.Time
}

func (PoolAccount) TableName() string { return "t_pool_account" }

// QuotaLedger records pool top-ups and employee allocations.
type QuotaLedger struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	Kind         string    `gorm:"size:32;not null;index" json:"kind"` // pool_topup | allocate | revoke | adjust
	UserID       int64     `gorm:"index" json:"userId"`                // 0 for pool-only ops
	AdminID      int64     `gorm:"index" json:"adminId"`
	Amount       float64   `gorm:"not null" json:"amount"`
	BalanceAfter float64   `json:"balanceAfter"`
	Note         string    `gorm:"size:512" json:"note"`
	CreatedAt    time.Time `gorm:"index" json:"createdAt"`
}

func (QuotaLedger) TableName() string { return "t_quota_ledger" }

// AlertConfig stores webhook notification settings (singleton id=1).
type AlertConfig struct {
	ID                int64      `gorm:"primaryKey" json:"id"`
	Enabled           bool       `gorm:"default:false" json:"enabled"`
	WebhookURL        string     `gorm:"size:1024" json:"webhookUrl"`
	ProviderThreshold float64    `gorm:"default:10" json:"providerThreshold"`
	PoolThreshold     float64    `gorm:"default:100" json:"poolThreshold"`
	EmployeeThreshold float64    `gorm:"default:5" json:"employeeThreshold"`
	NotifyAdminsOnly  bool       `gorm:"default:true" json:"notifyAdminsOnly"`
	LastCheckedAt     *time.Time `json:"lastCheckedAt"`
	LastAlertAt       *time.Time `json:"lastAlertAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

func (AlertConfig) TableName() string { return "t_alert_config" }

type AlertEvent struct {
	ID        int64     `gorm:"primaryKey"`
	Level     string    `gorm:"size:16"` // info | warn | critical
	Source    string    `gorm:"size:64"` // pool | provider | employee
	Title     string    `gorm:"size:256"`
	Message   string    `gorm:"type:text"`
	Delivered bool      `gorm:"default:false"`
	CreatedAt time.Time `gorm:"index"`
}

func (AlertEvent) TableName() string { return "t_alert_event" }

// ProviderAPIKey is channel-side upstream key pool (UI Providers page).
type ProviderAPIKey struct {
	ID                 int64  `gorm:"primaryKey"`
	ProviderID         int64  `gorm:"index;not null"`
	KeyName            string `gorm:"size:128;not null"`
	KeyPrefix          string `gorm:"size:32"`
	KeyCipher          string `gorm:"size:512"`
	BaseURL            string `gorm:"column:base_url;size:512"` // optional per-key endpoint; empty → provider.base_url
	Enabled            bool   `gorm:"default:true"`
	Weight             int    `gorm:"default:100"`
	RateLimitPerMinute int    `gorm:"default:60"`
	DailyQuota         int64  `gorm:"default:0"`
	UsedQuotaToday     int64  `gorm:"default:0"`
	TotalRequests      int64  `gorm:"default:0"`
	TotalTokens        int64  `gorm:"default:0"`
	Status             string `gorm:"size:32;default:active"` // active | invalid (auth failures)
	LastUsedAt         *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	// Key-pool state (see backend/pkg/keypool, docs/CHANNELS.md).
	Priority            int    `gorm:"default:0"` // tier: lower value is tried first
	QuotaDay            string `gorm:"size:10"`   // day UsedQuotaToday belongs to (YYYY-MM-DD)
	CooldownUntil       *time.Time
	ConsecutiveFailures int    `gorm:"default:0"`
	LastErrorClass      string `gorm:"size:32"` // rate_limited | server_error | timeout | auth | network | ...
	LastErrorAt         *time.Time
	LastCheckedAt       *time.Time // last active/manual probe
}

func (ProviderAPIKey) TableName() string { return "t_provider_api_key" }

// MCPServer stores client-facing MCP server configs (not executed in-gateway).
type MCPServer struct {
	ID          int64  `gorm:"primaryKey"`
	Name        string `gorm:"uniqueIndex;size:128;not null"`
	Transport   string `gorm:"size:32;not null"` // stdio | sse | http
	Command     string `gorm:"size:512"`
	ArgsJSON    string `gorm:"type:text"`
	URL         string `gorm:"size:512"`
	EnvJSON     string `gorm:"type:text"`
	Description string `gorm:"size:512"`
	Enabled     bool   `gorm:"default:true"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (MCPServer) TableName() string { return "t_mcp_server" }

type Skill struct {
	ID        int64  `gorm:"primaryKey"`
	Name      string `gorm:"uniqueIndex;size:128;not null"`
	Content   string `gorm:"type:text;not null"`
	TagsJSON  string `gorm:"type:text"`
	Enabled   bool   `gorm:"default:true"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Skill) TableName() string { return "t_skill" }

type Prompt struct {
	ID            int64  `gorm:"primaryKey"`
	Name          string `gorm:"uniqueIndex;size:128;not null"`
	Body          string `gorm:"type:text;not null"`
	VariablesJSON string `gorm:"type:text"`
	ToolScope     string `gorm:"size:64;default:all"`
	Enabled       bool   `gorm:"default:true"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (Prompt) TableName() string { return "t_prompt" }

type Session struct {
	ID        int64     `gorm:"primaryKey"`
	Title     string    `gorm:"size:256;not null"`
	Source    string    `gorm:"size:64;default:manual"` // manual | request_log | import
	ModelID   string    `gorm:"size:128"`
	UserID    int64     `gorm:"index"`
	MetaJSON  string    `gorm:"type:text"`
	CreatedAt time.Time `gorm:"index"`
	UpdatedAt time.Time
}

func (Session) TableName() string { return "t_session" }

type SessionTurn struct {
	ID        int64  `gorm:"primaryKey"`
	SessionID int64  `gorm:"index;not null"`
	Role      string `gorm:"size:32;not null"`
	Content   string `gorm:"type:text"`
	ToolsJSON string `gorm:"type:text"`
	Seq       int    `gorm:"default:0"`
	CreatedAt time.Time
}

func (SessionTurn) TableName() string { return "t_session_turn" }

// RoutingConfig is a singleton row (id=1) for Direct / Routing / Aggregation mode.
type RoutingConfig struct {
	ID               int64  `gorm:"primaryKey"`
	Mode             string `gorm:"size:32;not null;default:direct"` // direct | routing | aggregation
	DefaultProvider  string `gorm:"size:64"`
	DefaultGroupCode string `gorm:"size:64"`
	FailoverJSON     string `gorm:"type:text"`
	UpdatedAt        time.Time
}

func (RoutingConfig) TableName() string { return "t_routing_config" }

type RequestLog struct {
	ID            int64  `gorm:"primaryKey"`
	RequestID     string `gorm:"uniqueIndex;size:64;not null"`
	UserID        int64  `gorm:"index"`
	APIKeyID      string `gorm:"size:32"`
	ModelID       string `gorm:"size:128;index"`
	ProviderCode  string `gorm:"size:64"`
	ProviderKeyID int64  `gorm:"index"`    // pool key that served the request (id only, never the key)
	UpstreamModel string `gorm:"size:128"` // set only when a model mapping rewrote the model
	Mode          string `gorm:"size:32"`
	StatusCode    int
	Success       bool `gorm:"index"`
	LatencyMs     int64
	InputTokens   int64
	OutputTokens  int64
	ErrorMessage  string    `gorm:"size:512"`
	CreatedAt     time.Time `gorm:"index"`
}

func (RequestLog) TableName() string { return "t_request_log" }

// --- External order delivery (淘宝/闲鱼等渠道发货) ---

type PlatformConfig struct {
	ID               int64  `gorm:"primaryKey"`
	Platform         string `gorm:"uniqueIndex;size:32;not null"`
	Name             string `gorm:"size:64;not null"`
	AppKey           string `gorm:"size:128"`
	AppSecret        string `gorm:"size:256"`
	WebhookSecret    string `gorm:"size:128"`
	WebhookURL       string `gorm:"size:512"`
	DeliveryTemplate string `gorm:"type:text"`
	AutoCreateUser   bool   `gorm:"default:true"`
	AutoDelivery     bool   `gorm:"default:true"`
	Enabled          bool   `gorm:"default:true"`
	ConfigJSON       string `gorm:"type:text"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (PlatformConfig) TableName() string { return "t_platform_config" }

type ProductSKU struct {
	ID            int64   `gorm:"primaryKey"`
	Platform      string  `gorm:"size:32;index"`
	SKU           string  `gorm:"size:100;not null;index"`
	Name          string  `gorm:"size:128;not null"`
	Description   string  `gorm:"size:512"`
	Category      string  `gorm:"size:32;index;default:addon"` // gpt_membership | codex_pack | grok | finished_account | addon
	PriceCNY      float64 `gorm:"default:0"`
	OfficialUSD   float64 `gorm:"default:0"`
	Badge         string  `gorm:"size:64"`
	SortOrder     int     `gorm:"default:100"`
	QuotaType     string  `gorm:"size:32;default:tokens"`
	QuotaTokens   int64   `gorm:"default:0"`
	QuotaRequests int64   `gorm:"default:0"`
	ValidityDays  int     `gorm:"default:30"`
	AllowedModels string  `gorm:"type:text"`
	RateLimit     *int
	Enabled       bool `gorm:"default:true"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (ProductSKU) TableName() string { return "t_product_sku" }

type ExternalOrder struct {
	ID              int64  `gorm:"primaryKey"`
	Platform        string `gorm:"size:32;not null;index"`
	ExternalOrderID string `gorm:"size:100;not null;index"`
	ExternalItemID  string `gorm:"size:100"`
	SKU             string `gorm:"size:100"`
	BuyerNick       string `gorm:"size:100"`
	BuyerPhone      string `gorm:"size:32"`
	BuyerEmail      string `gorm:"size:128"`
	BuyerMessage    string `gorm:"type:text"`
	Quantity        int    `gorm:"default:1"`
	Amount          float64
	UserID          *int64
	APIKeyID        string `gorm:"size:32"`
	Status          string `gorm:"size:32;default:pending;index"`
	DeliveryMethod  string `gorm:"size:32"`
	DeliveryContent string `gorm:"type:text"`
	DeliveryTime    *time.Time
	FailReason      string    `gorm:"size:512"`
	RetryCount      int       `gorm:"default:0"`
	RawJSON         string    `gorm:"type:text"`
	CreatedAt       time.Time `gorm:"index"`
	UpdatedAt       time.Time
}

func (ExternalOrder) TableName() string { return "t_external_order" }

type DeliveryLog struct {
	ID        int64  `gorm:"primaryKey"`
	OrderID   int64  `gorm:"index;not null"`
	Action    string `gorm:"size:32;not null"`
	Status    string `gorm:"size:32;not null"`
	Message   string `gorm:"type:text"`
	CreatedAt time.Time
}

func (DeliveryLog) TableName() string { return "t_delivery_log" }
