package data

import "time"

type User struct {
	ID           int64     `gorm:"primaryKey"`
	Username     string    `gorm:"uniqueIndex;size:64;not null"`
	Email        string    `gorm:"uniqueIndex;size:128;not null"`
	PasswordHash string    `gorm:"size:255;not null"`
	DisplayName  string    `gorm:"size:128"`
	Status       int       `gorm:"default:1"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (User) TableName() string { return "t_user" }

type APIKey struct {
	ID                 int64      `gorm:"primaryKey"`
	UserID             int64      `gorm:"index;not null"`
	KeyID              string     `gorm:"uniqueIndex;size:32;not null"`
	KeyHash            string     `gorm:"uniqueIndex;size:128;not null"`
	KeyPrefix          string     `gorm:"size:32;not null"`
	Name               string     `gorm:"size:100;not null"`
	Description        string     `gorm:"size:500"`
	Status             int        `gorm:"default:1"`
	AllowedModelsJSON  string     `gorm:"column:allowed_models;type:text"`
	RateLimitOverride  *int
	ExpiresAt          *time.Time
	LastUsedAt         *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	Deleted            bool       `gorm:"default:false"`
}

func (APIKey) TableName() string { return "t_api_key" }

type Provider struct {
	ID                 int64     `gorm:"primaryKey"`
	ProviderCode       string    `gorm:"uniqueIndex;size:64;not null"`
	ProviderName       string    `gorm:"size:128;not null"`
	BaseURL            string    `gorm:"size:512;not null"`
	APIKey             string    `gorm:"size:512"`
	Priority           int       `gorm:"default:0"`
	RateLimitPerMinute *int
	Timeout            *int
	Enabled            bool      `gorm:"default:true"`
	HealthStatus       int       `gorm:"default:0"`
	ConfigJSON         string    `gorm:"type:text"`
	CreatedAt          time.Time
	UpdatedAt          time.Time
	Deleted            bool      `gorm:"default:false"`
}

func (Provider) TableName() string { return "t_provider" }

type Model struct {
	ID              int64     `gorm:"primaryKey"`
	ModelID         string    `gorm:"uniqueIndex;size:128;not null"`
	DisplayName     string    `gorm:"size:128;not null"`
	ProviderCode    string    `gorm:"index;size:64;not null"`
	ModelType       string    `gorm:"size:32;not null"`
	ContextWindow   *int
	MaxOutputTokens *int
	InputPrice      float64   `gorm:"not null"`
	OutputPrice     float64   `gorm:"not null"`
	FeaturesJSON    string    `gorm:"column:features;type:text"`
	FallbackJSON    string    `gorm:"column:fallback_chain;type:text"`
	Enabled         bool      `gorm:"default:true"`
	Deprecated      bool      `gorm:"default:false"`
	Description     string    `gorm:"type:text"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Deleted         bool      `gorm:"default:false"`
}

func (Model) TableName() string { return "t_model" }

type ModelGroup struct {
	ID              int64     `gorm:"primaryKey"`
	GroupCode       string    `gorm:"uniqueIndex;size:64;not null"`
	GroupName       string    `gorm:"size:128;not null"`
	PriceMultiplier float64   `gorm:"default:1"`
	Description     string    `gorm:"size:512"`
	Enabled         bool      `gorm:"default:true"`
	SortOrder       int       `gorm:"default:100"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Deleted         bool      `gorm:"default:false"`
}

func (ModelGroup) TableName() string { return "t_model_group" }

type ModelGroupMember struct {
	ID        int64     `gorm:"primaryKey"`
	GroupID   int64     `gorm:"index;not null"`
	ModelID   string    `gorm:"index;size:128;not null"`
	CreatedAt time.Time
}

func (ModelGroupMember) TableName() string { return "t_model_group_member" }

type BillingAccount struct {
	ID        int64     `gorm:"primaryKey"`
	UserID    int64     `gorm:"uniqueIndex;not null"`
	Balance   float64   `gorm:"default:0"`
	Currency  string    `gorm:"size:8;default:USD"`
	UpdatedAt time.Time
}

func (BillingAccount) TableName() string { return "t_billing_account" }

type BillingRecord struct {
	ID            int64     `gorm:"primaryKey"`
	UserID        int64     `gorm:"index;not null"`
	APIKeyID      string    `gorm:"size:32"`
	ModelID       string    `gorm:"size:128"`
	InputTokens   int64
	OutputTokens  int64
	Cost          float64
	RequestID     string    `gorm:"size:64"`
	CreatedAt     time.Time `gorm:"index"`
}

func (BillingRecord) TableName() string { return "t_billing_record" }

// ProviderAPIKey is channel-side upstream key pool (UI Providers page).
type ProviderAPIKey struct {
	ID                 int64      `gorm:"primaryKey"`
	ProviderID         int64      `gorm:"index;not null"`
	KeyName            string     `gorm:"size:128;not null"`
	KeyPrefix          string     `gorm:"size:32"`
	KeyCipher          string     `gorm:"size:512"`
	Enabled            bool       `gorm:"default:true"`
	Weight             int        `gorm:"default:100"`
	RateLimitPerMinute int        `gorm:"default:60"`
	DailyQuota         int64      `gorm:"default:0"`
	UsedQuotaToday     int64      `gorm:"default:0"`
	TotalRequests      int64      `gorm:"default:0"`
	TotalTokens        int64      `gorm:"default:0"`
	Status             string     `gorm:"size:32;default:active"`
	LastUsedAt         *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

func (ProviderAPIKey) TableName() string { return "t_provider_api_key" }

// MCPServer stores client-facing MCP server configs (not executed in-gateway).
type MCPServer struct {
	ID          int64     `gorm:"primaryKey"`
	Name        string    `gorm:"uniqueIndex;size:128;not null"`
	Transport   string    `gorm:"size:32;not null"` // stdio | sse | http
	Command     string    `gorm:"size:512"`
	ArgsJSON    string    `gorm:"type:text"`
	URL         string    `gorm:"size:512"`
	EnvJSON     string    `gorm:"type:text"`
	Description string    `gorm:"size:512"`
	Enabled     bool      `gorm:"default:true"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (MCPServer) TableName() string { return "t_mcp_server" }

type Skill struct {
	ID        int64     `gorm:"primaryKey"`
	Name      string    `gorm:"uniqueIndex;size:128;not null"`
	Content   string    `gorm:"type:text;not null"`
	TagsJSON  string    `gorm:"type:text"`
	Enabled   bool      `gorm:"default:true"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Skill) TableName() string { return "t_skill" }

type Prompt struct {
	ID            int64     `gorm:"primaryKey"`
	Name          string    `gorm:"uniqueIndex;size:128;not null"`
	Body          string    `gorm:"type:text;not null"`
	VariablesJSON string    `gorm:"type:text"`
	ToolScope     string    `gorm:"size:64;default:all"`
	Enabled       bool      `gorm:"default:true"`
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
	ID        int64     `gorm:"primaryKey"`
	SessionID int64     `gorm:"index;not null"`
	Role      string    `gorm:"size:32;not null"`
	Content   string    `gorm:"type:text"`
	ToolsJSON string    `gorm:"type:text"`
	Seq       int       `gorm:"default:0"`
	CreatedAt time.Time
}

func (SessionTurn) TableName() string { return "t_session_turn" }

// RoutingConfig is a singleton row (id=1) for Direct / Routing / Aggregation mode.
type RoutingConfig struct {
	ID                 int64     `gorm:"primaryKey"`
	Mode               string    `gorm:"size:32;not null;default:direct"` // direct | routing | aggregation
	DefaultProvider    string    `gorm:"size:64"`
	DefaultGroupCode   string    `gorm:"size:64"`
	FailoverJSON       string    `gorm:"type:text"`
	UpdatedAt          time.Time
}

func (RoutingConfig) TableName() string { return "t_routing_config" }

type RequestLog struct {
	ID           int64     `gorm:"primaryKey"`
	RequestID    string    `gorm:"uniqueIndex;size:64;not null"`
	UserID       int64     `gorm:"index"`
	APIKeyID     string    `gorm:"size:32"`
	ModelID      string    `gorm:"size:128;index"`
	ProviderCode string    `gorm:"size:64"`
	Mode         string    `gorm:"size:32"`
	StatusCode   int
	LatencyMs    int64
	ErrorMessage string    `gorm:"size:512"`
	CreatedAt    time.Time `gorm:"index"`
}

func (RequestLog) TableName() string { return "t_request_log" }
