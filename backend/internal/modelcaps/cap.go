package modelcaps

import (
	"encoding/json"
	"strings"
)

// Cap is the physical token ceiling and capability flags for one upstream model.
type Cap struct {
	MaxOut        int      // dedicated output ceiling; 0 = unknown
	MaxIn         int      // context / input ceiling; 0 = unknown
	Features      []string // vision, function_calling, json_mode, ...
	AllowedParams []string // top-level JSON keys; empty = do not strip
}

func parseStringList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func hasFeature(features []string, want string) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	for _, f := range features {
		if strings.ToLower(strings.TrimSpace(f)) == want {
			return true
		}
	}
	return false
}

// FeatureVision / FeatureTools / FeatureJSON are gate feature codes.
const (
	FeatureVision = "vision"
	FeatureTools  = "function_calling"
	FeatureJSON   = "json_mode"
)
