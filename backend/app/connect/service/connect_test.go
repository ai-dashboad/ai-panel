package service

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&data.User{}, &data.APIKey{}, &data.Provider{}, &data.Model{}, &data.ModelGroup{},
		&data.ModelGroupMember{}, &data.ModelLabel{},
	); err != nil {
		t.Fatal(err)
	}
	if err := data.EnsureCatalog(db); err != nil {
		t.Fatal(err)
	}
	return db
}

type metaResp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    Meta   `json:"data"`
}

func newHandler(db *gorm.DB) (http.Handler, *auth.Manager) {
	jwt := auth.NewManager("test-secret", 1)
	mux := http.NewServeMux()
	(&ConnectService{DB: db}).RegisterRoutes(mux)
	return mw.JWTOptional(jwt, db)(mux), jwt
}

func doMeta(t *testing.T, h http.Handler, jwt *auth.Manager, uid int64, query string, mod func(*http.Request)) (*httptest.ResponseRecorder, metaResp) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/connect/meta"+query, nil)
	if jwt != nil {
		tok, _, err := jwt.Issue(uid, "u", "employee")
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	if mod != nil {
		mod(req)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	var out metaResp
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr, out
}

func family(m Meta, name string) FamilyEntry {
	for _, f := range m.Families {
		if f.Family == name {
			return f
		}
	}
	return FamilyEntry{}
}

func TestMetaRequiresAuth(t *testing.T) {
	h, _ := newHandler(testDB(t))
	rr, _ := doMeta(t, h, nil, 0, "", nil)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 without token, got %d", rr.Code)
	}
}

func TestMetaFamiliesAndDefaults(t *testing.T) {
	t.Setenv(EnvPublicURL, "")
	db := testDB(t)
	h, jwt := newHandler(db)
	rr, out := doMeta(t, h, jwt, 1, "", func(r *http.Request) { r.Host = "panel.example.com" })
	if rr.Code != 200 || out.Code != 200 {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	m := out.Data
	if m.BaseURL != "http://panel.example.com" || m.BaseURLSource != "request" {
		t.Fatalf("base=%q source=%q", m.BaseURL, m.BaseURLSource)
	}
	if m.OpenAIBase != "http://panel.example.com/v1" || m.AnthropicBase != "http://panel.example.com" {
		t.Fatalf("bases: %q %q", m.OpenAIBase, m.AnthropicBase)
	}
	if m.Endpoints.Messages != "http://panel.example.com/v1/messages" || m.Endpoints.ChatCompletions != "http://panel.example.com/v1/chat/completions" {
		t.Fatalf("endpoints: %+v", m.Endpoints)
	}
	if m.GeminiNative {
		t.Fatal("gateway has no gemini-native routes; geminiNative must be false")
	}
	if len(m.Families) != 4 {
		t.Fatalf("want 4 families, got %d", len(m.Families))
	}
	for name, want := range map[string]string{
		FamilyClaude: "claude-sonnet-4-5",
		FamilyOpenAI: "gpt-4.1",
		FamilyGemini: "gemini-2.0-flash",
		FamilyOther:  "deepseek-chat",
	} {
		f := family(m, name)
		if f.Recommended != want {
			t.Errorf("family %s recommended=%q want %q", name, f.Recommended, want)
		}
		if len(f.Models) == 0 {
			t.Errorf("family %s has no models", name)
		}
	}
	// Non-chat endpoints (embedding / image / video) must never be offered.
	for _, f := range m.Families {
		for _, e := range f.Models {
			if strings.Contains(e.ID, "embedding") || strings.Contains(e.ID, "image") || strings.Contains(e.ID, "video") {
				t.Errorf("non-chat model leaked into %s: %s", f.Family, e.ID)
			}
		}
	}
	// Claude models classified correctly and tiers resolved.
	if m.ClaudeTiers["opus"] != "claude-opus-4-1" || m.ClaudeTiers["sonnet"] != "claude-sonnet-4-5" || m.ClaudeTiers["haiku"] != "claude-3-5-haiku-20241022" {
		t.Errorf("claude tiers: %+v", m.ClaudeTiers)
	}
	for _, e := range family(m, FamilyClaude).Models {
		if !e.AnthropicCompatible {
			t.Errorf("claude model %s should be anthropic-compatible", e.ID)
		}
	}
	// Group code is attached from the seeded groups.
	var sawGroup bool
	for _, e := range family(m, FamilyClaude).Models {
		if e.GroupCode == "claude-official" {
			sawGroup = true
		}
	}
	if !sawGroup {
		t.Error("expected claude models to carry group code claude-official")
	}
	// The response must never contain anything key-like.
	if strings.Contains(rr.Body.String(), "sk-") {
		t.Error("meta response must not contain key material")
	}
}

func TestMetaRespectsAllowedModelsOfKey(t *testing.T) {
	t.Setenv(EnvPublicURL, "")
	db := testDB(t)
	now := time.Now()
	allowed, _ := json.Marshal([]string{"claude-opus-4", "gpt-4o-mini"})
	if err := db.Create(&data.APIKey{
		UserID: 7, KeyID: "abc123", KeyHash: "h1", KeyPrefix: "sk-abc...", Name: "restricted", Status: 1,
		AllowedModelsJSON: string(allowed), CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&data.APIKey{
		UserID: 7, KeyID: "open01", KeyHash: "h2", KeyPrefix: "sk-open...", Name: "open", Status: 1,
		CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&data.APIKey{
		UserID: 8, KeyID: "other1", KeyHash: "h3", KeyPrefix: "sk-oth...", Name: "someone else", Status: 1,
		CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	h, jwt := newHandler(db)

	_, out := doMeta(t, h, jwt, 7, "?keyId=abc123", nil)
	m := out.Data
	if !m.KeyRestricted || m.KeyID != "abc123" {
		t.Fatalf("restricted=%v keyId=%q", m.KeyRestricted, m.KeyID)
	}
	if got := family(m, FamilyClaude); len(got.Models) != 1 || got.Models[0].ID != "claude-opus-4" || got.Recommended != "claude-opus-4" {
		t.Fatalf("claude family: %+v", got)
	}
	if got := family(m, FamilyOpenAI); len(got.Models) != 1 || got.Models[0].ID != "gpt-4o-mini" {
		t.Fatalf("openai family: %+v", got)
	}
	for _, name := range []string{FamilyGemini, FamilyOther} {
		if f := family(m, name); len(f.Models) != 0 || f.Recommended != "" {
			t.Fatalf("family %s should be empty: %+v", name, f)
		}
	}

	// Unrestricted key → everything.
	_, out = doMeta(t, h, jwt, 7, "?keyId=open01", nil)
	if out.Data.KeyRestricted || len(family(out.Data, FamilyGemini).Models) == 0 {
		t.Fatalf("open key should not restrict: %+v", out.Data.KeyRestricted)
	}

	// Someone else's key and unknown keys are rejected (no existence leak across users).
	for _, id := range []string{"other1", "nope"} {
		_, out = doMeta(t, h, jwt, 7, "?keyId="+id, nil)
		if out.Code != 404 {
			t.Fatalf("keyId=%s: want business code 404, got %d", id, out.Code)
		}
	}
}

func TestResolvePublicBaseURLPrefersDB(t *testing.T) {
	t.Setenv(EnvPublicURL, "https://env.example.com")
	db, err := gorm.Open(sqlite.Open("file:connect_puburl?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&data.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	sys := system.Settings{PublicBaseURL: "https://db.example.com/panel/"}
	if err := system.Save(db, sys); err != nil {
		t.Fatal(err)
	}
	system.Invalidate()
	t.Cleanup(system.Invalidate)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "ignored.example.com"
	got, src := ResolvePublicBaseURL(db, req)
	if got != "https://db.example.com/panel" || src != "db" {
		t.Fatalf("got (%q,%q)", got, src)
	}
}

func TestPublicBaseURLDerivation(t *testing.T) {
	cases := []struct {
		name   string
		env    string
		mod    func(*http.Request)
		want   string
		source string
	}{
		{"plain request", "", func(r *http.Request) { r.Host = "127.0.0.1:8080" }, "http://127.0.0.1:8080", "request"},
		{"forwarded proto+host", "", func(r *http.Request) {
			r.Host = "internal:8080"
			r.Header.Set("X-Forwarded-Proto", "https")
			r.Header.Set("X-Forwarded-Host", "ai.example.com")
		}, "https://ai.example.com", "forwarded"},
		{"forwarded list takes first", "", func(r *http.Request) {
			r.Header.Set("X-Forwarded-Proto", "https, http")
			r.Header.Set("X-Forwarded-Host", "a.example.com, b.example.com")
		}, "https://a.example.com", "forwarded"},
		{"forwarded proto only", "", func(r *http.Request) {
			r.Host = "ai.example.com"
			r.Header.Set("X-Forwarded-Proto", "https")
		}, "https://ai.example.com", "forwarded"},
		{"direct TLS", "", func(r *http.Request) {
			r.Host = "ai.example.com"
			r.TLS = &tls.ConnectionState{}
		}, "https://ai.example.com", "request"},
		{"env wins and trims slash", "https://panel.corp.io/", func(r *http.Request) {
			r.Header.Set("X-Forwarded-Host", "evil.example.com")
		}, "https://panel.corp.io", "env"},
		{"env keeps path prefix", "https://corp.io/panel/", nil, "https://corp.io/panel", "env"},
		{"invalid env falls back", "ftp://x", func(r *http.Request) { r.Host = "h.example.com" }, "http://h.example.com", "request"},
		{"malicious forwarded host ignored", "", func(r *http.Request) {
			r.Host = "good.example.com"
			r.Header.Set("X-Forwarded-Host", "evil.com/path?x=1@y")
		}, "http://good.example.com", "request"},
		{"malicious forwarded proto ignored", "", func(r *http.Request) {
			r.Host = "good.example.com"
			r.Header.Set("X-Forwarded-Proto", "javascript")
		}, "http://good.example.com", "request"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(EnvPublicURL, tc.env)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/connect/meta", nil)
			if tc.mod != nil {
				tc.mod(req)
			}
			got, src := PublicBaseURL(req)
			if got != tc.want || src != tc.source {
				t.Fatalf("got (%q,%q) want (%q,%q)", got, src, tc.want, tc.source)
			}
		})
	}
}

func TestClassifyFamily(t *testing.T) {
	for id, want := range map[string]string{
		"claude-sonnet-4":         FamilyClaude,
		"gpt-4o":                  FamilyOpenAI,
		"o3-mini":                 FamilyOpenAI,
		"o1":                      FamilyOpenAI,
		"gemini-2.0-flash":        FamilyGemini,
		"deepseek-chat":           FamilyOther,
		"openrouter/auto":         FamilyOther,
		"kimi-k3":                 FamilyOther,
		"qwen-plus":               FamilyOther,
		"deepseek-ai/DeepSeek-V3": FamilyOther,
		"MiniMax-Text-01":         FamilyOther,
		"opus-something-else":     FamilyOther,
	} {
		prov := ""
		if got := ClassifyFamily(id, prov); got != want {
			t.Errorf("%s → %s want %s", id, got, want)
		}
	}
	if ClassifyFamily("custom-model", "anthropic") != FamilyClaude {
		t.Error("provider anthropic must classify as claude")
	}
	if ClassifyFamily("custom-model", "google") != FamilyGemini {
		t.Error("provider google must classify as gemini")
	}
}

func TestBuildMetaOtherPrefersAnthropicCompatibleFallback(t *testing.T) {
	models := []data.Model{
		{ModelID: "aaa-openai-only", ProviderCode: "x", ModelType: "CHAT", EndpointType: "chat", ProtocolsJSON: `["openai"]`},
		{ModelID: "zzz-dual", ProviderCode: "x", ModelType: "CHAT", EndpointType: "chat", ProtocolsJSON: `["openai","anthropic"]`},
	}
	m := BuildMeta("https://x.io/", "env", models, nil, nil)
	if got := family(m, FamilyOther).Recommended; got != "zzz-dual" {
		t.Fatalf("recommended=%q", got)
	}
	if m.BaseURL != "https://x.io" || m.OpenAIBase != "https://x.io/v1" {
		t.Fatalf("trailing slash not normalised: %+v", m)
	}
}
