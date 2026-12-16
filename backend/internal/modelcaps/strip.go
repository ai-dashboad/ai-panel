package modelcaps

import "strings"

// coreParams are never stripped — required for every protocol body.
var coreParams = map[string]struct{}{
	"model": {}, "messages": {}, "input": {}, "instructions": {}, "system": {},
	"stream": {}, "stream_options": {}, "max_tokens": {}, "max_completion_tokens": {},
	"max_output_tokens": {},
}

// Strip removes top-level keys not in allow (or cap.AllowedParams).
// Returns the filtered map and the list of dropped keys. Empty allow + empty
// cap.AllowedParams means "do not strip".
func Strip(raw map[string]any, cap Cap, profileAllow []string) (out map[string]any, dropped []string) {
	if raw == nil {
		return nil, nil
	}
	allow := profileAllow
	if len(cap.AllowedParams) > 0 {
		allow = cap.AllowedParams
	}
	if len(allow) == 0 {
		return raw, nil
	}
	set := map[string]struct{}{}
	for _, k := range allow {
		set[strings.ToLower(strings.TrimSpace(k))] = struct{}{}
	}
	out = make(map[string]any, len(raw))
	for k, v := range raw {
		lk := strings.ToLower(k)
		if _, ok := coreParams[lk]; ok {
			out[k] = v
			continue
		}
		if _, ok := set[lk]; ok {
			out[k] = v
			continue
		}
		dropped = append(dropped, k)
	}
	return out, dropped
}
