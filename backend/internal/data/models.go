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
