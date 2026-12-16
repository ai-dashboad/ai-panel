package data

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/modelcaps"
	"gorm.io/gorm"
)

// defaultFeaturesForMode returns conservative feature flags for seeded caps.
func defaultFeaturesForMode(mode string) string {
	switch strings.ToLower(mode) {
	case "chat", "responses", "completion", "":
		b, _ := json.Marshal([]string{"function_calling"})
		return string(b)
	default:
		return "[]"
	}
}

// EnsureUpstreamCaps loads embed rows into t_upstream_model_cap when empty, or when force.
// Existing source=custom rows are never overwritten.
func EnsureUpstreamCaps(db *gorm.DB, force bool) error {
	return WithLock(context.Background(), db, "upstream-caps-seed", 0, func() error {
		return ensureUpstreamCaps(db, force)
	})
}

func ensureUpstreamCaps(db *gorm.DB, force bool) error {
	ref := modelcaps.SourceRef()
	var n int64
	if err := db.Model(&UpstreamModelCap{}).Count(&n).Error; err != nil {
		return err
	}
	storedRef := DictValue(db, DictGatewayFlag, "caps_source_ref")
	if n > 0 && !force && storedRef == ref && ref != "" {
		return nil
	}

	rows := modelcaps.EmbeddedRows()
	if len(rows) == 0 {
		return nil
	}
	now := time.Now()

	if n == 0 {
		batch := make([]UpstreamModelCap, 0, len(rows))
		for _, r := range rows {
			batch = append(batch, UpstreamModelCap{
				ProviderCode:    r.ProviderCode,
				ModelID:         r.ModelID,
				MaxInputTokens:  r.MaxIn,
				MaxOutputTokens: r.MaxOut,
				Mode:            r.Mode,
				FeaturesJSON:    defaultFeaturesForMode(r.Mode),
				Source:          CapSourceSeed,
				Enabled:         true,
				CreatedAt:       now,
				UpdatedAt:       now,
			})
		}
		if err := db.CreateInBatches(batch, 200).Error; err != nil {
			return err
		}
		return upsertDictItem(db, DictGatewayFlag, "caps_source_ref", "Caps source ref", ref, 100)
	}

	// force (or source_ref drift): update seed rows / insert missing; never touch custom.
	custom := map[string]struct{}{}
	var customs []UpstreamModelCap
	if err := db.Select("provider_code", "model_id").Where("source = ?", CapSourceCustom).Find(&customs).Error; err != nil {
		return err
	}
	for _, c := range customs {
		custom[c.ProviderCode+"\x00"+c.ModelID] = struct{}{}
	}

	for _, r := range rows {
		key := r.ProviderCode + "\x00" + r.ModelID
		if _, ok := custom[key]; ok {
			continue
		}
		var existing UpstreamModelCap
		err := db.Where("provider_code = ? AND model_id = ?", r.ProviderCode, r.ModelID).First(&existing).Error
		if err == gorm.ErrRecordNotFound {
			row := UpstreamModelCap{
				ProviderCode: r.ProviderCode, ModelID: r.ModelID,
				MaxInputTokens: r.MaxIn, MaxOutputTokens: r.MaxOut, Mode: r.Mode,
				FeaturesJSON: defaultFeaturesForMode(r.Mode), Source: CapSourceSeed,
				Enabled: true, CreatedAt: now, UpdatedAt: now,
			}
			if err := db.Create(&row).Error; err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if existing.Source == CapSourceCustom {
			continue
		}
		if err := db.Model(&existing).Updates(map[string]interface{}{
			"max_input_tokens":  r.MaxIn,
			"max_output_tokens": r.MaxOut,
			"mode":              r.Mode,
			"updated_at":        now,
		}).Error; err != nil {
			return err
		}
	}
	return upsertDictItem(db, DictGatewayFlag, "caps_source_ref", "Caps source ref", ref, 100)
}

func upsertDictItem(db *gorm.DB, typeCode, itemCode, label, value string, sort int) error {
	now := time.Now()
	var existing SysDictItem
	err := db.Where("type_code = ? AND item_code = ?", typeCode, itemCode).First(&existing).Error
	if err == gorm.ErrRecordNotFound {
		return db.Create(&SysDictItem{
			TypeCode: typeCode, ItemCode: itemCode, Label: label, Value: value,
			Sort: sort, Enabled: true, CreatedAt: now, UpdatedAt: now,
		}).Error
	}
	if err != nil {
		return err
	}
	return db.Model(&existing).Updates(map[string]interface{}{
		"value": value, "updated_at": now,
	}).Error
}
