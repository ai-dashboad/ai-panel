package modelcaps

import (
	"encoding/json"
	"strings"
)

// SeedRow is one embed entry suitable for DB upsert into t_upstream_model_cap.
type SeedRow struct {
	Key          string // original embed key, e.g. groq/qwen/qwen3.8-27b
	ProviderCode string
	ModelID      string
	MaxIn        int
	MaxOut       int
	Mode         string
}

// EmbeddedRows returns unique (provider, model) rows from the embed table.
// When multiple keys collapse to the same pair, the stricter ceilings win.
func EmbeddedRows() []SeedRow {
	ensure()
	var doc fileDoc
	if err := json.Unmarshal(capsJSON, &doc); err != nil {
		return nil
	}
	best := map[string]SeedRow{}
	for key, e := range doc.Models {
		lk := strings.ToLower(strings.TrimSpace(key))
		if lk == "" {
			continue
		}
		if e.MaxOutputTokens <= 0 && e.MaxInputTokens <= 0 {
			continue
		}
		provider := strings.ToLower(strings.TrimSpace(e.Provider))
		modelID := lk
		if i := strings.IndexByte(lk, '/'); i > 0 {
			if provider == "" {
				provider = lk[:i]
			}
			modelID = lk[i+1:]
		}
		if provider == "" {
			provider = "unknown"
		}
		if modelID == "" {
			continue
		}
		row := SeedRow{
			Key:          lk,
			ProviderCode: provider,
			ModelID:      modelID,
			MaxIn:        e.MaxInputTokens,
			MaxOut:       e.MaxOutputTokens,
			Mode:         e.Mode,
		}
		k := provider + "\x00" + modelID
		if prev, ok := best[k]; ok {
			row.MaxOut = minPositive(row.MaxOut, prev.MaxOut)
			row.MaxIn = minPositive(row.MaxIn, prev.MaxIn)
			if row.Mode == "" {
				row.Mode = prev.Mode
			}
		}
		best[k] = row
	}
	out := make([]SeedRow, 0, len(best))
	for _, r := range best {
		out = append(out, r)
	}
	return out
}
