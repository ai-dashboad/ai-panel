package data

import "time"

// UpstreamModelCap is an admin-maintainable upstream physical capability row.
// Distinct from t_model (sellable catalog).
type UpstreamModelCap struct {
	ID                int64     `gorm:"primaryKey"`
	ProviderCode      string    `gorm:"column:provider_code;size:64;uniqueIndex:uk_upstream_cap;not null;index"`
	ModelID           string    `gorm:"column:model_id;size:256;uniqueIndex:uk_upstream_cap;not null"`
	MaxInputTokens    int       `gorm:"column:max_input_tokens;default:0"`
	MaxOutputTokens   int       `gorm:"column:max_output_tokens;default:0"`
	Mode              string    `gorm:"size:32"`
	FeaturesJSON      string    `gorm:"column:features_json;type:text"`       // ["vision","function_calling",...]
	AllowedParamsJSON string    `gorm:"column:allowed_params_json;type:text"` // ["temperature",...] empty = no strip
	Source            string    `gorm:"size:16;default:seed;index"`           // seed | custom
	Enabled           bool      `gorm:"default:true;index"`
	CreatedAt         time.Time `gorm:"not null"`
	UpdatedAt         time.Time `gorm:"not null"`
}

func (UpstreamModelCap) TableName() string { return "t_upstream_model_cap" }

const (
	CapSourceSeed   = "seed"
	CapSourceCustom = "custom"
)
