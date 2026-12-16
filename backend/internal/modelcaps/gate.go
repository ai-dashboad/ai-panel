package modelcaps

import "strings"

// RequestNeeds describes which capabilities a client request requires.
type RequestNeeds struct {
	Vision bool
	Tools  bool
	JSON   bool
}

// GateResult is the outcome of a capability pre-check.
type GateResult struct {
	OK      bool
	Feature string // missing feature code when !OK
	Message string
}

// Gate checks that upstream (and optional catalog) features cover the request.
// Empty feature lists mean "unknown" and do not reject (soft).
func Gate(needs RequestNeeds, upstream Cap, catalogFeatures []string) GateResult {
	check := func(need bool, code string) GateResult {
		if !need {
			return GateResult{OK: true}
		}
		// Prefer upstream features when present; else catalog.
		feats := upstream.Features
		if len(feats) == 0 {
			feats = catalogFeatures
		}
		if len(feats) == 0 {
			return GateResult{OK: true} // unknown → soft allow
		}
		if hasFeature(feats, code) {
			return GateResult{OK: true}
		}
		return GateResult{
			OK:      false,
			Feature: code,
			Message: "upstream model does not support " + code,
		}
	}
	if r := check(needs.Vision, FeatureVision); !r.OK {
		return r
	}
	if r := check(needs.Tools, FeatureTools); !r.OK {
		return r
	}
	if r := check(needs.JSON, FeatureJSON); !r.OK {
		// json_mode often piggybacks on function_calling for chat; accept either.
		if hasFeature(upstream.Features, FeatureTools) || hasFeature(catalogFeatures, FeatureTools) {
			return GateResult{OK: true}
		}
		return r
	}
	return GateResult{OK: true}
}

// DetectNeeds inspects a raw request map (any of the three protocols).
func DetectNeeds(raw map[string]any) RequestNeeds {
	var n RequestNeeds
	if raw == nil {
		return n
	}
	if tools, ok := raw["tools"]; ok && tools != nil {
		switch t := tools.(type) {
		case []any:
			n.Tools = len(t) > 0
		default:
			n.Tools = true
		}
	}
	if rf, ok := raw["response_format"].(map[string]any); ok {
		typ, _ := rf["type"].(string)
		if strings.Contains(strings.ToLower(typ), "json") {
			n.JSON = true
		}
	}
	if text, ok := raw["text"].(map[string]any); ok {
		if f, ok := text["format"].(map[string]any); ok {
			typ, _ := f["type"].(string)
			if strings.Contains(strings.ToLower(typ), "json") {
				n.JSON = true
			}
		}
	}
	n.Vision = bodyHasImage(raw)
	return n
}

func bodyHasImage(raw map[string]any) bool {
	if msgs, ok := raw["messages"].([]any); ok {
		for _, m := range msgs {
			mm, _ := m.(map[string]any)
			if contentHasImage(mm["content"]) {
				return true
			}
		}
	}
	if input, ok := raw["input"].([]any); ok {
		for _, m := range input {
			mm, _ := m.(map[string]any)
			if contentHasImage(mm["content"]) {
				return true
			}
			if strings.EqualFold(str(mm["type"]), "input_image") {
				return true
			}
		}
	}
	return false
}

func contentHasImage(content any) bool {
	switch c := content.(type) {
	case []any:
		for _, p := range c {
			pm, _ := p.(map[string]any)
			typ := strings.ToLower(str(pm["type"]))
			if typ == "image" || typ == "image_url" || typ == "input_image" {
				return true
			}
		}
	}
	return false
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
