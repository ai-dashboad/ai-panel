// Package service implements the "Connect" helper API: it tells a signed-in user
// which base URLs and models to put into their CLI / IDE clients.
//
// Security: this package NEVER sees API key plaintext. API keys are stored hashed
// and the Connect UI generates every config snippet client-side. The only
// key-related input is the (non-secret) keyId, used to respect allowed_models.
package service

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/modelmap"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

// EnvPublicURL overrides the public base URL derived from the request.
const EnvPublicURL = "AI_PANEL_PUBLIC_URL"

// Model families returned by /connect/meta (stable order).
const (
	FamilyClaude = "claude"
	FamilyOpenAI = "openai"
	FamilyGemini = "gemini"
	FamilyOther  = "other"
)

var familyOrder = []string{FamilyClaude, FamilyOpenAI, FamilyGemini, FamilyOther}

// preferred default model ids per family, best first. The first one that is
// actually available to the caller wins; otherwise a deterministic fallback.
var preferredDefaults = map[string][]string{
	FamilyClaude: {"claude-sonnet-4-5", "claude-sonnet-4", "claude-3-5-sonnet-20241022", "claude-opus-4-1", "claude-opus-4"},
	FamilyOpenAI: {"gpt-4.1", "gpt-4o", "gpt-4o-mini", "o3-mini", "o1"},
	FamilyGemini: {"gemini-2.0-flash", "gemini-1.5-pro", "gemini-1.5-flash"},
	FamilyOther:  {"deepseek-chat", "kimi-k2.5", "glm-4-plus", "qwen-plus", "deepseek-v4.1-flash"},
}

type ConnectService struct{ DB *gorm.DB }

func (s *ConnectService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/connect/meta", s.meta)
}

// ModelEntry is one chat-capable model offered to the caller.
type ModelEntry struct {
	ID                  string   `json:"id"`
	DisplayName         string   `json:"displayName"`
	Provider            string   `json:"provider"`
	Protocols           []string `json:"protocols"`
	AnthropicCompatible bool     `json:"anthropicCompatible"`
	GroupCode           string   `json:"groupCode,omitempty"`
	ContextWindow       *int     `json:"contextWindow,omitempty"`
	MaxOutputTokens     *int     `json:"maxOutputTokens,omitempty"`
}

// FamilyEntry groups models and carries a recommended default.
type FamilyEntry struct {
	Family      string       `json:"family"`
	Recommended string       `json:"recommended"`
	Models      []ModelEntry `json:"models"`
}

// Endpoints lists the concrete URLs the gateway exposes (verified against dispatch routes).
type Endpoints struct {
	ChatCompletions string `json:"chatCompletions"`
	Responses       string `json:"responses"`
	Messages        string `json:"messages"`
	Models          string `json:"models"`
}

// Meta is the payload of GET /api/v1/connect/meta.
type Meta struct {
	BaseURL       string        `json:"baseUrl"`
	BaseURLSource string        `json:"baseUrlSource"` // env | forwarded | request
	OpenAIBase    string        `json:"openaiBase"`    // <base>/v1
	AnthropicBase string        `json:"anthropicBase"` // <base> (client appends /v1/messages)
	Endpoints     Endpoints     `json:"endpoints"`
	KeyID         string        `json:"keyId,omitempty"`
	KeyRestricted bool          `json:"keyRestricted"`
	Families      []FamilyEntry `json:"families"`
	// ClaudeTiers: suggested ids for ANTHROPIC_DEFAULT_{OPUS,SONNET,HAIKU}_MODEL.
	ClaudeTiers map[string]string `json:"claudeTiers"`
	// GeminiNative is false: the gateway has no /v1beta Gemini-native routes, so
	// Gemini CLI (native protocol) cannot use it directly. Gemini models are still
	// reachable via the OpenAI-compatible endpoint.
	GeminiNative bool `json:"geminiNative"`
}

func (s *ConnectService) meta(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}

	var allowed []string
	keyID := strings.TrimSpace(r.URL.Query().Get("keyId"))
	if keyID != "" {
		var k data.APIKey
		if err := s.DB.Where("key_id = ? AND user_id = ? AND deleted = ?", keyID, uid, false).First(&k).Error; err != nil {
			response.WriteFail(w, 200, bizerr.NotFound, "API key not found")
			return
		}
		if k.AllowedModelsJSON != "" {
			_ = json.Unmarshal([]byte(k.AllowedModelsJSON), &allowed)
		}
	}

	var rows []data.Model
	s.DB.Where("deleted = ? AND enabled = ? AND deprecated = ?", false, true, false).Find(&rows)
	rows = applyModelMappings(s.DB, rows)
	// Same visibility as /v1/models: hide public names restricted to other user groups.
	mapRules := modelmap.Load(s.DB)
	userGroups := modelmap.UserGroups(s.DB, uid)
	filtered := rows[:0]
	for _, m := range rows {
		if modelmap.Hidden(mapRules, m.ModelID, userGroups) {
			continue
		}
		filtered = append(filtered, m)
	}
	rows = filtered
	groups := primaryGroupCodes(s.DB)

	base, source := ResolvePublicBaseURL(s.DB, r)
	out := BuildMeta(base, source, rows, groups, allowed)
	out.KeyID = keyID
	response.WriteOK(w, out)
}

// applyModelMappings ensures Connect lists public model names from enabled mappings.
// When a mapping's public id is missing from the catalog, a synthetic row is derived from the upstream model.
func applyModelMappings(db *gorm.DB, rows []data.Model) []data.Model {
	if db == nil {
		return rows
	}
	var maps []data.ModelMapping
	if err := db.Where("enabled = ?", true).Find(&maps).Error; err != nil || len(maps) == 0 {
		return rows
	}
	byID := map[string]data.Model{}
	for _, m := range rows {
		byID[m.ModelID] = m
	}
	out := append([]data.Model(nil), rows...)
	seenPublic := map[string]bool{}
	for _, m := range rows {
		seenPublic[m.ModelID] = true
	}
	for _, mp := range maps {
		pub := strings.TrimSpace(mp.PublicModel)
		up := strings.TrimSpace(mp.UpstreamModel)
		if pub == "" || seenPublic[pub] {
			continue
		}
		src, ok := byID[up]
		if !ok {
			src, ok = byID[pub]
		}
		if !ok {
			// still advertise the public name so clients can request it through the gateway
			src = data.Model{
				ModelID: pub, DisplayName: pub, ProviderCode: mp.ProviderCode,
				ModelType: "CHAT", EndpointType: "chat", Enabled: true,
			}
		} else {
			src.ModelID = pub
			if src.DisplayName == "" || src.DisplayName == up {
				src.DisplayName = pub
			}
			if mp.ProviderCode != "" {
				src.ProviderCode = mp.ProviderCode
			}
		}
		out = append(out, src)
		seenPublic[pub] = true
	}
	return out
}

// BuildMeta is pure (no DB / request) so it is unit-testable.
func BuildMeta(base, source string, models []data.Model, groups map[string]string, allowed []string) Meta {
	allow := map[string]bool{}
	for _, a := range allowed {
		if a = strings.TrimSpace(a); a != "" {
			allow[a] = true
		}
	}
	restricted := len(allow) > 0

	byFamily := map[string][]ModelEntry{}
	for _, m := range models {
		if !isChatModel(m) {
			continue
		}
		if restricted && !allow[m.ModelID] {
			continue
		}
		protos := parseProtocols(m.ProtocolsJSON)
		fam := ClassifyFamily(m.ModelID, m.ProviderCode)
		byFamily[fam] = append(byFamily[fam], ModelEntry{
			ID: m.ModelID, DisplayName: m.DisplayName, Provider: m.ProviderCode,
			Protocols: protos, AnthropicCompatible: contains(protos, "anthropic"),
			GroupCode: groups[m.ModelID], ContextWindow: m.ContextWindow,
			MaxOutputTokens: m.MaxOutputTokens,
		})
	}

	families := make([]FamilyEntry, 0, len(familyOrder))
	for _, fam := range familyOrder {
		list := byFamily[fam]
		sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
		if list == nil {
			list = []ModelEntry{}
		}
		families = append(families, FamilyEntry{Family: fam, Recommended: recommend(fam, list), Models: list})
	}

	base = strings.TrimRight(base, "/")
	return Meta{
		BaseURL: base, BaseURLSource: source,
		OpenAIBase: base + "/v1", AnthropicBase: base,
		Endpoints: Endpoints{
			ChatCompletions: base + "/v1/chat/completions",
			Responses:       base + "/v1/responses",
			Messages:        base + "/v1/messages",
			Models:          base + "/v1/models",
		},
		KeyRestricted: restricted,
		Families:      families,
		ClaudeTiers:   claudeTiers(byFamily[FamilyClaude]),
		GeminiNative:  false,
	}
}

func isChatModel(m data.Model) bool {
	ep := strings.ToLower(m.EndpointType)
	if ep == "" {
		ep = "chat"
	}
	return ep == "chat" && strings.EqualFold(m.ModelType, "CHAT")
}

// ClassifyFamily maps a model to claude / openai / gemini / other.
func ClassifyFamily(modelID, provider string) string {
	id := strings.ToLower(modelID)
	p := strings.ToLower(provider)
	switch {
	case p == "anthropic" || strings.Contains(id, "claude"):
		return FamilyClaude
	case p == "google" || strings.Contains(id, "gemini"):
		return FamilyGemini
	case p == "openai" || strings.HasPrefix(id, "gpt-") || strings.HasPrefix(id, "chatgpt") ||
		strings.HasPrefix(id, "codex") || isOSeries(id):
		return FamilyOpenAI
	}
	return FamilyOther
}

// isOSeries matches OpenAI reasoning ids: o1, o1-mini, o3-mini, o4-mini ...
func isOSeries(id string) bool {
	if len(id) < 2 || id[0] != 'o' || id[1] < '0' || id[1] > '9' {
		return false
	}
	return len(id) == 2 || id[2] == '-' || (id[2] >= '0' && id[2] <= '9')
}

func recommend(family string, list []ModelEntry) string {
	if len(list) == 0 {
		return ""
	}
	have := map[string]bool{}
	for _, m := range list {
		have[m.ID] = true
	}
	for _, id := range preferredDefaults[family] {
		if have[id] {
			return id
		}
	}
	// Deterministic fallback: prefer anthropic-compatible for "other" (Claude Code
	// can only use those), then lexicographically first.
	if family == FamilyOther {
		for _, m := range list {
			if m.AnthropicCompatible {
				return m.ID
			}
		}
	}
	return list[0].ID
}

// preferred ids per Claude tier (best first); lexical-highest id is the fallback.
var preferredTiers = map[string][]string{
	"opus":   {"claude-opus-4-1", "claude-opus-4"},
	"sonnet": {"claude-sonnet-4-5", "claude-sonnet-4", "claude-3-5-sonnet-20241022"},
	"haiku":  {"claude-3-5-haiku-20241022", "claude-3-haiku-20240307"},
}

// claudeTiers picks opus / sonnet / haiku ids for ANTHROPIC_DEFAULT_*_MODEL.
func claudeTiers(list []ModelEntry) map[string]string {
	tiers := map[string]string{"opus": "", "sonnet": "", "haiku": ""}
	have := map[string]bool{}
	for _, m := range list {
		have[m.ID] = true
	}
	for tier := range tiers {
		for _, id := range preferredTiers[tier] {
			if have[id] {
				tiers[tier] = id
				break
			}
		}
		if tiers[tier] != "" {
			continue
		}
		for _, m := range list {
			if strings.Contains(strings.ToLower(m.ID), tier) && m.ID > tiers[tier] {
				tiers[tier] = m.ID
			}
		}
	}
	return tiers
}

func parseProtocols(raw string) []string {
	var p []string
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &p)
	}
	if len(p) == 0 {
		return []string{"openai"}
	}
	return p
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// primaryGroupCodes maps model id → code of its lowest-sort-order enabled group.
func primaryGroupCodes(db *gorm.DB) map[string]string {
	type row struct {
		ModelID   string
		GroupCode string
		SortOrder int
	}
	var rows []row
	db.Table(data.ModelGroupMember{}.TableName()+" AS m").
		Select("m.model_id, g.group_code, g.sort_order").
		Joins("JOIN "+data.ModelGroup{}.TableName()+" g ON g.id = m.group_id AND g.deleted = ? AND g.enabled = ?", false, true).
		Order("g.sort_order asc, g.id asc").
		Scan(&rows)
	out := map[string]string{}
	for _, r := range rows {
		if _, seen := out[r.ModelID]; !seen {
			out[r.ModelID] = r.GroupCode
		}
	}
	return out
}

// PublicBaseURL returns the externally visible origin (no trailing slash) and
// where it came from: env (AI_PANEL_PUBLIC_URL) > forwarded headers > request.
// Prefer ResolvePublicBaseURL when a DB handle is available (system settings first).
func PublicBaseURL(r *http.Request) (string, string) {
	return ResolvePublicBaseURL(nil, r)
}

// ResolvePublicBaseURL prefers t_system_setting.publicBaseUrl, then AI_PANEL_PUBLIC_URL,
// then forwarded headers / the request host.
func ResolvePublicBaseURL(db *gorm.DB, r *http.Request) (string, string) {
	if db != nil {
		if v := strings.TrimRight(strings.TrimSpace(system.Effective(db).PublicBaseURL), "/"); v != "" {
			if u, err := url.Parse(v); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && validHost(u.Host) {
				return strings.TrimRight(u.Scheme+"://"+u.Host+u.Path, "/"), "db"
			}
		}
	}
	if v := strings.TrimSpace(os.Getenv(EnvPublicURL)); v != "" {
		if u, err := url.Parse(v); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && validHost(u.Host) {
			// Keep an optional path prefix (reverse proxy under /panel), drop query/fragment.
			return strings.TrimRight(u.Scheme+"://"+u.Host+u.Path, "/"), "env"
		}
	}

	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	source := "request"
	host := r.Host

	if p := firstToken(r.Header.Get("X-Forwarded-Proto")); p == "http" || p == "https" {
		scheme = p
		source = "forwarded"
	}
	if h := firstToken(r.Header.Get("X-Forwarded-Host")); h != "" && validHost(h) {
		host = h
		source = "forwarded"
	}
	if !validHost(host) {
		host = "localhost"
	}
	return scheme + "://" + host, source
}

func firstToken(v string) string {
	if i := strings.IndexByte(v, ','); i >= 0 {
		v = v[:i]
	}
	return strings.ToLower(strings.TrimSpace(v))
}

// validHost accepts host[:port] made of hostname / IPv4 / [IPv6] characters only,
// so a spoofed header cannot inject paths, credentials or whitespace.
func validHost(h string) bool {
	if h == "" || len(h) > 255 {
		return false
	}
	for _, c := range h {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '.', c == '-', c == ':', c == '[', c == ']':
		default:
			return false
		}
	}
	return true
}
