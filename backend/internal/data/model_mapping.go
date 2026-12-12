package data

import "time"

// ModelMapping rewrites the public model name a client sends (and is billed under) to the
// model name the upstream vendor expects. PublicModel may end in a single "*" wildcard
// ("claude-*"); an UpstreamModel ending in "*" re-appends the matched suffix.
type ModelMapping struct {
	ID            int64  `gorm:"primaryKey"`
	PublicModel   string `gorm:"size:128;not null;uniqueIndex:ux_model_mapping"`
	ProviderCode  string `gorm:"size:64;not null;default:'';uniqueIndex:ux_model_mapping"` // "" = every provider
	UpstreamModel string `gorm:"size:128;not null"`
	GroupCodes    string `gorm:"size:255"` // comma separated user groups allowed to see/use the rule; "" = everyone
	Enabled       bool   `gorm:"default:true"`
	Description   string `gorm:"size:255"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (ModelMapping) TableName() string { return "t_model_mapping" }
