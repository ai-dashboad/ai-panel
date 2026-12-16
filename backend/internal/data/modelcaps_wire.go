package data

import (
	"github.com/ai-dashboad/ai-panel/backend/internal/modelcaps"
	"gorm.io/gorm"
)

// InstallModelcapsStore sets the process-wide modelcaps Store to prefer DB rows.
func InstallModelcapsStore(db *gorm.DB) {
	modelcaps.SetDefault(modelcaps.NewCachedStore(func() []modelcaps.CapRow {
		var rows []UpstreamModelCap
		_ = db.Where("enabled = ?", true).Find(&rows).Error
		out := make([]modelcaps.CapRow, 0, len(rows))
		for _, r := range rows {
			out = append(out, modelcaps.CapRow{
				ProviderCode:      r.ProviderCode,
				ModelID:           r.ModelID,
				MaxIn:             r.MaxInputTokens,
				MaxOut:            r.MaxOutputTokens,
				FeaturesJSON:      r.FeaturesJSON,
				AllowedParamsJSON: r.AllowedParamsJSON,
			})
		}
		return out
	}))
}
