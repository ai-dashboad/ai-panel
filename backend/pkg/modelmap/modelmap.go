// Package modelmap resolves public model names to upstream model names (t_model_mapping).
//
// Public models are still ordinary t_model rows: they own the pricing, so billing is
// unchanged by a mapping. A mapping only changes what is sent to the upstream vendor and
// makes the gateway echo the public name back to the client.
package modelmap

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"gorm.io/gorm"
)

// UserGroups resolves the visibility groups of a user. The tree has no user-group entity
// yet, so the group is the user's role (admin | employee); replace this hook when real
// groups exist.
var UserGroups = func(db *gorm.DB, userID int64) []string {
	var role string
	if db == nil || userID == 0 {
		return nil
	}
	_ = db.Model(&data.User{}).Select("role").Where("id = ?", userID).Scan(&role).Error
	if role == "" {
		return nil
	}
	return []string{role}
}

// Load returns the enabled mappings (small table, loaded once per request).
func Load(db *gorm.DB) []data.ModelMapping {
	var rows []data.ModelMapping
	if err := db.Where("enabled = ?", true).Find(&rows).Error; err != nil {
		return nil // table may not exist yet in minimal test schemas
	}
	return rows
}

func isWildcard(pattern string) bool { return strings.HasSuffix(pattern, "*") }

func matches(pattern, name string) (suffix string, ok bool) {
	if isWildcard(pattern) {
		prefix := strings.TrimSuffix(pattern, "*")
		if strings.HasPrefix(name, prefix) {
			return name[len(prefix):], true
		}
		return "", false
	}
	return "", pattern == name
}

func inGroups(m data.ModelMapping, groups []string) bool {
	if strings.TrimSpace(m.GroupCodes) == "" {
		return true
	}
	for _, want := range strings.Split(m.GroupCodes, ",") {
		want = strings.TrimSpace(want)
		for _, g := range groups {
			if want != "" && strings.EqualFold(want, g) {
				return true
			}
		}
	}
	return false
}

// specificity orders candidate rules: exact beats wildcard, provider-specific beats generic,
// a longer wildcard prefix beats a shorter one.
func specificity(m data.ModelMapping) [3]int {
	s := [3]int{}
	if !isWildcard(m.PublicModel) {
		s[0] = 1
	}
	if m.ProviderCode != "" {
		s[1] = 1
	}
	s[2] = len(m.PublicModel)
	return s
}

func better(a, b data.ModelMapping) bool {
	sa, sb := specificity(a), specificity(b)
	for i := range sa {
		if sa[i] != sb[i] {
			return sa[i] > sb[i]
		}
	}
	return a.ID < b.ID
}

// Resolve returns the upstream model for public when serving provider providerCode to a user in
// groups. mapped=false means "send the public name unchanged".
func Resolve(rules []data.ModelMapping, public, providerCode string, groups []string) (upstream string, mapped bool) {
	var best *data.ModelMapping
	var bestSuffix string
	for i := range rules {
		m := rules[i]
		if !m.Enabled || (m.ProviderCode != "" && m.ProviderCode != providerCode) || !inGroups(m, groups) {
			continue
		}
		suf, ok := matches(m.PublicModel, public)
		if !ok {
			continue
		}
		if best == nil || better(m, *best) {
			cp := m
			best, bestSuffix = &cp, suf
		}
	}
	if best == nil {
		return public, false
	}
	up := best.UpstreamModel
	if strings.HasSuffix(up, "*") {
		up = strings.TrimSuffix(up, "*") + bestSuffix
	}
	if up == "" || up == public {
		return public, false
	}
	return up, true
}

// Hidden reports whether public is hidden from groups: at least one rule matches the name but
// every matching rule is restricted to other groups.
func Hidden(rules []data.ModelMapping, public string, groups []string) bool {
	matched, allowed := false, false
	for _, m := range rules {
		if !m.Enabled {
			continue
		}
		if _, ok := matches(m.PublicModel, public); !ok {
			continue
		}
		matched = true
		if inGroups(m, groups) {
			allowed = true
		}
	}
	return matched && !allowed
}

// Leading "@" is allowed so Cloudflare Workers AI ids (@cf/..., @hf/...) validate.
var nameRe = regexp.MustCompile(`^[A-Za-z0-9@][A-Za-z0-9._:/@+\-]*\*?$`)

// ValidateNames checks a mapping's names. Wildcards are only allowed as a single trailing "*".
func ValidateNames(public, upstream string) error {
	public, upstream = strings.TrimSpace(public), strings.TrimSpace(upstream)
	if public == "" || upstream == "" {
		return errors.New("publicModel and upstreamModel are required")
	}
	if len(public) > 128 || len(upstream) > 128 {
		return errors.New("model names must be at most 128 characters")
	}
	for _, s := range []string{public, upstream} {
		if strings.Count(s, "*") > 1 || (strings.Contains(s, "*") && !strings.HasSuffix(s, "*")) {
			return errors.New("a wildcard (*) is only allowed as the last character")
		}
		for _, r := range s {
			if unicode.IsSpace(r) || unicode.IsControl(r) {
				return errors.New("model names must not contain whitespace")
			}
		}
		if !nameRe.MatchString(s) {
			return errors.New("invalid model name: " + s)
		}
	}
	if strings.HasSuffix(upstream, "*") && !strings.HasSuffix(public, "*") {
		return errors.New("upstreamModel may only end in * when publicModel is a wildcard")
	}
	if public == "*" {
		return errors.New("publicModel needs a prefix before the wildcard")
	}
	return nil
}

// NormalizeGroups canonicalises a comma separated group list.
func NormalizeGroups(s string) string {
	var out []string
	seen := map[string]bool{}
	for _, g := range strings.Split(s, ",") {
		g = strings.TrimSpace(g)
		if g != "" && !seen[strings.ToLower(g)] {
			seen[strings.ToLower(g)] = true
			out = append(out, g)
		}
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// ---------- JSON helpers ----------

// RewriteRequestModel sets the top-level "model" of a JSON request body.
func RewriteRequestModel(body []byte, upstream string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var m map[string]json.RawMessage
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	b, _ := json.Marshal(upstream)
	m["model"] = b
	return marshalNoEscape(m)
}

func marshalNoEscape(v interface{}) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// EchoModel rewrites the upstream model name in a response body or one SSE event payload back to
// the public name: top-level "model" (chat), "message.model" (Anthropic message_start) and
// "response.model" (Responses). Payloads that do not mention the upstream name are returned as is.
func EchoModel(payload []byte, upstream, public string) []byte {
	if upstream == "" || upstream == public || !bytes.Contains(payload, []byte(upstream)) {
		return payload
	}
	var top map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	if err := dec.Decode(&top); err != nil || top == nil {
		return payload
	}
	pub, _ := json.Marshal(public)
	changed := false
	swap := func(obj map[string]json.RawMessage) bool {
		raw, ok := obj["model"]
		if !ok {
			return false
		}
		var cur string
		if json.Unmarshal(raw, &cur) != nil || cur != upstream {
			return false
		}
		obj["model"] = pub
		return true
	}
	if swap(top) {
		changed = true
	}
	for _, k := range []string{"message", "response"} {
		raw, ok := top[k]
		if !ok {
			continue
		}
		var inner map[string]json.RawMessage
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if d.Decode(&inner) != nil || inner == nil {
			continue
		}
		if swap(inner) {
			b, err := marshalNoEscape(inner)
			if err != nil {
				continue
			}
			top[k] = b
			changed = true
		}
	}
	if !changed {
		return payload
	}
	out, err := marshalNoEscape(top)
	if err != nil {
		return payload
	}
	return out
}
