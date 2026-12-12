package service

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
	"github.com/ai-dashboad/ai-panel/backend/pkg/secretbox"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type apiEnv struct {
	t   *testing.T
	db  *gorm.DB
	mux *http.ServeMux
}

func newAPIEnv(t *testing.T) *apiEnv {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&data.User{}, &data.Provider{}, &data.Model{}, &data.ProviderAPIKey{}, &data.ModelMapping{}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&ProviderService{DB: db}).RegisterRoutes(mux)
	return &apiEnv{t: t, db: db, mux: mux}
}

type envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"message"`
	Data json.RawMessage `json:"data"`
}

// call sends a JSON request as the given role ("" = anonymous).
func (a *apiEnv) call(method, path string, body interface{}, role string) (envelope, string) {
	a.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	if role != "" {
		ctx := context.WithValue(req.Context(), mw.CtxUserID, int64(1))
		ctx = context.WithValue(ctx, mw.CtxRole, role)
		req = req.WithContext(ctx)
	}
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	var env envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return env, rec.Body.String()
}

func (a *apiEnv) ok(method, path string, body interface{}) map[string]interface{} {
	a.t.Helper()
	env, raw := a.call(method, path, body, "admin")
	if env.Code != 200 {
		a.t.Fatalf("%s %s -> %d %s (%s)", method, path, env.Code, env.Msg, raw)
	}
	var out map[string]interface{}
	_ = json.Unmarshal(env.Data, &out)
	return out
}

func (a *apiEnv) fail(method, path string, body interface{}) envelope {
	a.t.Helper()
	env, raw := a.call(method, path, body, "admin")
	if env.Code == 200 {
		a.t.Fatalf("%s %s should have failed: %s", method, path, raw)
	}
	return env
}

func TestKeyEndpointsRequireAdmin(t *testing.T) {
	a := newAPIEnv(t)
	for _, c := range []struct{ m, p string }{
		{"GET", "/api/v1/providers/keys"}, {"POST", "/api/v1/providers/keys"}, {"POST", "/api/v1/providers/keys/1/reset"}, {"PUT", "/api/v1/providers/keys/1"},
		{"DELETE", "/api/v1/providers/keys/1"}, {"POST", "/api/v1/providers"}, {"PUT", "/api/v1/providers/1"},
		{"DELETE", "/api/v1/providers/1"}, {"POST", "/api/v1/admin/providers/1/keys/1/test"},
		{"GET", "/api/v1/admin/model-mappings"}, {"POST", "/api/v1/admin/model-mappings"},
		{"PUT", "/api/v1/admin/model-mappings/1"}, {"DELETE", "/api/v1/admin/model-mappings/1"},
	} {
		for _, role := range []string{"", "employee"} {
			if env, _ := a.call(c.m, c.p, map[string]interface{}{}, role); env.Code == 200 {
				t.Errorf("%s %s as %q must be refused", c.m, c.p, role)
			}
		}
	}
}

func TestProviderAndKeyCRUDEncryptsAndMasks(t *testing.T) {
	t.Setenv(secretbox.EnvSecretKey, "api-test-key")
	t.Setenv(secretbox.EnvJWTSecret, "")
	a := newAPIEnv(t)
	const secret = "sk-ant-api03-ABCDEFGHIJKLMNOPQRSTUVWXYZ-0123456789"
	prov := a.ok("POST", "/api/v1/providers", map[string]interface{}{"type": "acme", "name": "Acme", "baseUrl": "http://x/v1", "apiKey": secret, "healthProbe": true})
	pid := int(prov["id"].(float64))
	if prov["healthProbe"] != true {
		t.Fatalf("healthProbe flag not stored: %v", prov)
	}

	var rawProv, rawKey string
	a.db.Raw("SELECT api_key FROM t_provider").Scan(&rawProv)
	a.db.Raw("SELECT key_cipher FROM t_provider_api_key").Scan(&rawKey)
	if !strings.HasPrefix(rawProv, "enc:v1:") || !strings.HasPrefix(rawKey, "enc:v1:") {
		t.Fatalf("keys must be encrypted at rest: %q / %q", rawProv, rawKey)
	}

	second := a.ok("POST", "/api/v1/providers/keys", map[string]interface{}{
		"providerId": pid, "keyName": "second", "apiKey": "sk-second-0123456789abcdef", "weight": 0, "priority": 2,
		"rateLimitPerMinute": 0, "dailyQuota": 1000})
	if second["weight"].(float64) != 0 || second["rateLimitPerMinute"].(float64) != 0 || second["priority"].(float64) != 2 || second["dailyQuota"].(float64) != 1000 {
		t.Fatalf("explicit zero/limits must be stored as given: %v", second)
	}

	for _, path := range []string{"/api/v1/providers/keys", "/api/v1/providers", "/api/v1/providers/" + "1"} {
		_, raw := a.call("GET", path, nil, "admin")
		for _, banned := range []string{secret, "sk-second-0123456789abcdef", "enc:v1:", "keyCipher", "key_cipher", "KeyCipher", "apiKey"} {
			if strings.Contains(raw, banned) {
				t.Fatalf("GET %s exposes %q:\n%s", path, banned, raw)
			}
		}
	}
	_, rawCreate := a.call("POST", "/api/v1/providers/keys", map[string]interface{}{"providerId": pid, "keyName": "third", "apiKey": "sk-third-0123456789abcdef"}, "admin")
	if strings.Contains(rawCreate, "sk-third-0123456789abcdef") || strings.Contains(rawCreate, "enc:v1:") {
		t.Fatalf("create response leaks the key: %s", rawCreate)
	}
	// rotating provider.apiKey must reach the pool's "primary" key (the pool wins at dispatch time)
	a.ok("PUT", "/api/v1/providers/"+itoa(pid), map[string]interface{}{"apiKey": "sk-rotated-0123456789abcdef"})
	var primary data.ProviderAPIKey
	a.db.Where("key_name = ?", "primary").First(&primary)
	if pt, err := data.OpenUpstreamKey(primary.KeyCipher); err != nil || pt != "sk-rotated-0123456789abcdef" {
		t.Fatalf("primary key not rotated: %q %v", pt, err)
	}
	// validation
	if env := a.fail("POST", "/api/v1/providers/keys", map[string]interface{}{"providerId": pid}); !strings.Contains(env.Msg, "apiKey") {
		t.Fatalf("%+v", env)
	}
	a.fail("POST", "/api/v1/providers/keys", map[string]interface{}{"providerId": 999, "apiKey": "x"})
	a.fail("POST", "/api/v1/providers/keys", map[string]interface{}{"providerId": pid, "apiKey": "x", "weight": -1})
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestKeyUpdateRevivesInvalidKeyAndEnableDisable(t *testing.T) {
	a := newAPIEnv(t)
	p := data.Provider{ProviderCode: "p", ProviderName: "p", BaseURL: "http://x", Enabled: true}
	a.db.Create(&p)
	k := data.ProviderAPIKey{ProviderID: p.ID, KeyName: "k", KeyCipher: "sk-old", Enabled: true, Weight: 1, Status: "invalid"}
	data.CreateProviderAPIKey(a.db, &k)
	now := time.Now().Add(time.Hour)
	a.db.Model(&k).Updates(map[string]interface{}{"cooldown_until": now, "consecutive_failures": 5, "last_error_class": "auth"})

	out := a.ok("PUT", "/api/v1/providers/keys/"+itoa(int(k.ID)), map[string]interface{}{"apiKey": "sk-new-0123456789abcdef"})
	if out["status"] != "active" || out["state"] != "ready" || out["cooldownUntil"] != nil {
		t.Fatalf("a replaced credential gets a clean slate: %v", out)
	}
	// POST .../reset (used by the UI "Reset" button) clears an invalid key too
	a.db.Model(&k).Updates(map[string]interface{}{"status": "invalid", "consecutive_failures": 4})
	if out = a.ok("POST", "/api/v1/providers/keys/"+itoa(int(k.ID))+"/reset", nil); out["status"] != "active" || out["consecutiveFailures"].(float64) != 0 {
		t.Fatalf("%v", out)
	}
	out = a.ok("PUT", "/api/v1/providers/keys/"+itoa(int(k.ID)), map[string]interface{}{"enabled": false})
	if out["enabled"] != false || out["state"] != "disabled" {
		t.Fatalf("%v", out)
	}
	out = a.ok("PUT", "/api/v1/providers/keys/"+itoa(int(k.ID)), map[string]interface{}{"enabled": true, "weight": 7, "priority": 3, "rateLimitPerMinute": 10, "dailyQuota": 99})
	if out["enabled"] != true || out["weight"].(float64) != 7 || out["priority"].(float64) != 3 || out["rateLimitPerMinute"].(float64) != 10 || out["dailyQuota"].(float64) != 99 {
		t.Fatalf("%v", out)
	}
	a.fail("PUT", "/api/v1/providers/keys/"+itoa(int(k.ID)), map[string]interface{}{"priority": -4})
}

func TestTestKeyEndpoint(t *testing.T) {
	a := newAPIEnv(t)
	m := mockupstream.New(mockupstream.Config{APIKeys: []string{"sk-good"}})
	ts := httptest.NewServer(m)
	t.Cleanup(ts.Close)
	p := data.Provider{ProviderCode: "p", ProviderName: "p", BaseURL: ts.URL + "/v1", Protocol: "openai", Enabled: true}
	a.db.Create(&p)
	good := data.ProviderAPIKey{ProviderID: p.ID, KeyName: "good", KeyCipher: "sk-good", Enabled: true, Weight: 1, Status: "active"}
	bad := data.ProviderAPIKey{ProviderID: p.ID, KeyName: "bad", KeyCipher: "sk-bad-secret", Enabled: true, Weight: 1, Status: "active"}
	data.CreateProviderAPIKey(a.db, &good)
	data.CreateProviderAPIKey(a.db, &bad)

	path := func(k data.ProviderAPIKey) string {
		return "/api/v1/admin/providers/" + itoa(int(p.ID)) + "/keys/" + itoa(int(k.ID)) + "/test"
	}
	out := a.ok("POST", path(good), nil)
	if out["ok"] != true || out["httpStatus"].(float64) != 200 {
		t.Fatalf("%v", out)
	}
	if r := m.Requests(); len(r) != 1 || r[0].Method != "GET" || r[0].Path != "/v1/models" {
		t.Fatalf("manual test must be the free GET /models: %+v", r)
	}
	// failing test: class + state reported, secret never echoed; 3 failures demote the key
	for i := 0; i < 3; i++ {
		out = a.ok("POST", path(bad), nil)
		if out["ok"] != false || out["errorClass"] != "auth" {
			t.Fatalf("%v", out)
		}
		b, _ := json.Marshal(out)
		if strings.Contains(string(b), "sk-bad-secret") {
			t.Fatalf("test result leaks the key: %s", b)
		}
	}
	var row data.ProviderAPIKey
	a.db.First(&row, bad.ID)
	if row.Status != "invalid" {
		t.Fatalf("three auth failures must demote the key: %+v", row)
	}
	keys, _ := a.call("GET", "/api/v1/providers/keys?providerId="+itoa(int(p.ID)), nil, "admin")
	var list []map[string]interface{}
	_ = json.Unmarshal(keys.Data, &list)
	byName := map[string]map[string]interface{}{}
	for _, k := range list {
		byName[k["keyName"].(string)] = k
	}
	if byName["bad"]["state"] != "invalid" || byName["bad"]["lastErrorClass"] != "auth" || byName["bad"]["lastCheckedAt"] == nil {
		t.Fatalf("pool state missing from the key list: %v", byName["bad"])
	}
	if byName["good"]["state"] != "ready" || byName["good"]["successRate"] == nil {
		t.Fatalf("%v", byName["good"])
	}
	// unknown ids
	a.fail("POST", "/api/v1/admin/providers/9999/keys/1/test", nil)
	a.fail("POST", "/api/v1/admin/providers/"+itoa(int(p.ID))+"/keys/9999/test", nil)
}

func TestModelMappingCRUDAndValidation(t *testing.T) {
	a := newAPIEnv(t)
	a.db.Create(&data.Provider{ProviderCode: "openai", ProviderName: "o", BaseURL: "http://x", Enabled: true})

	created := a.ok("POST", "/api/v1/admin/model-mappings", map[string]interface{}{
		"publicModel": "gpt-4", "upstreamModel": "gpt-4o-2024-08-06", "description": "alias"})
	id := itoa(int(created["id"].(float64)))
	if created["wildcard"] != false || created["enabled"] != true {
		t.Fatalf("%v", created)
	}
	w := a.ok("POST", "/api/v1/admin/model-mappings", map[string]interface{}{
		"publicModel": "claude-*", "upstreamModel": "anthropic/claude-*", "providerCode": "openai", "groupCodes": []string{"admin", " employee ", "admin"}})
	if w["wildcard"] != true || len(w["groupCodes"].([]interface{})) != 2 {
		t.Fatalf("%v", w)
	}
	// duplicates (same public name + same provider scope) are rejected; a different provider scope is fine
	if env := a.fail("POST", "/api/v1/admin/model-mappings", map[string]interface{}{"publicModel": "gpt-4", "upstreamModel": "other"}); env.Code != 409 {
		t.Fatalf("duplicate must be a conflict: %+v", env)
	}
	a.ok("POST", "/api/v1/admin/model-mappings", map[string]interface{}{"publicModel": "gpt-4", "upstreamModel": "other", "providerCode": "openai"})
	// validation
	for name, body := range map[string]map[string]interface{}{
		"mid wildcard":      {"publicModel": "cl*ude", "upstreamModel": "x"},
		"double wildcard":   {"publicModel": "claude-**", "upstreamModel": "x"},
		"bare wildcard":     {"publicModel": "*", "upstreamModel": "x"},
		"upstream wildcard": {"publicModel": "exact", "upstreamModel": "x-*"},
		"empty upstream":    {"publicModel": "exact", "upstreamModel": ""},
		"whitespace":        {"publicModel": "a b", "upstreamModel": "x"},
		"unknown provider":  {"publicModel": "m", "upstreamModel": "x", "providerCode": "nope"},
	} {
		if env := a.fail("POST", "/api/v1/admin/model-mappings", body); env.Code != 400 {
			t.Errorf("%s: code %d", name, env.Code)
		}
	}
	// update, rename collision, disable, delete
	up := a.ok("PUT", "/api/v1/admin/model-mappings/"+id, map[string]interface{}{"upstreamModel": "gpt-4o", "enabled": false})
	if up["upstreamModel"] != "gpt-4o" || up["enabled"] != false || up["publicModel"] != "gpt-4" {
		t.Fatalf("%v", up)
	}
	a.fail("PUT", "/api/v1/admin/model-mappings/"+id, map[string]interface{}{"providerCode": "openai"}) // collides with the scoped gpt-4 rule
	a.fail("PUT", "/api/v1/admin/model-mappings/9999", map[string]interface{}{"upstreamModel": "x"})
	var rows []data.ModelMapping
	a.db.Find(&rows)
	if len(rows) != 3 {
		t.Fatalf("%d rows", len(rows))
	}
	a.ok("DELETE", "/api/v1/admin/model-mappings/"+id, nil)
	a.fail("DELETE", "/api/v1/admin/model-mappings/"+id, nil)
	list, _ := a.call("GET", "/api/v1/admin/model-mappings", nil, "admin")
	var out []map[string]interface{}
	_ = json.Unmarshal(list.Data, &out)
	if len(out) != 2 {
		t.Fatalf("%v", out)
	}
}
