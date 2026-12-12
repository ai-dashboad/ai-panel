package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newKeySvc(t *testing.T) *KeyService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&data.APIKey{}); err != nil {
		t.Fatal(err)
	}
	return &KeyService{DB: db}
}

func call(t *testing.T, h http.HandlerFunc, method, path, body string, pathVals map[string]string) map[string]interface{} {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), mw.CtxUserID, int64(1)))
	for k, v := range pathVals {
		req.SetPathValue(k, v)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	var env struct {
		Code int                    `json:"code"`
		Msg  string                 `json:"message"`
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s", rec.Body.String())
	}
	if env.Data == nil {
		env.Data = map[string]interface{}{}
	}
	env.Data["_code"] = float64(env.Code)
	env.Data["_msg"] = env.Msg
	return env.Data
}

func TestKeyLimitsCreateUpdateAndLiveUsage(t *testing.T) {
	s := newKeySvc(t)
	created := call(t, s.create, "POST", "/api/v1/keys", `{"name":"k","rateLimitPerMinute":30,"tokenLimitPerMinute":9000,"maxConcurrency":4}`, nil)
	if created["_code"] != float64(200) {
		t.Fatalf("%v", created)
	}
	id := created["id"].(string)
	if created["rateLimitPerMinute"] != float64(30) || created["tokenLimitPerMinute"] != float64(9000) || created["maxConcurrency"] != float64(4) {
		t.Fatalf("overrides not echoed: %v", created)
	}
	eff := created["effectiveLimits"].(map[string]interface{})
	if eff["rpm"] != float64(30) || eff["tpm"] != float64(9000) || eff["maxConcurrency"] != float64(4) || eff["rpmIsDefault"] != false {
		t.Fatalf("effective %v", eff)
	}

	// live usage comes from the shared limiter
	l, d := ratelimit.Default().Acquire(context.Background(), []ratelimit.Subject{{ID: ratelimit.KeySubject(id), Limits: ratelimit.Limits{RPM: 30, TPM: 9000, MaxConcurrent: 4}}}, 120)
	if d != nil {
		t.Fatal(d)
	}
	got := call(t, s.get, "GET", "/api/v1/keys/"+id, "", map[string]string{"keyId": id})
	use := got["usage"].(map[string]interface{})
	if use["rpmUsed"] != float64(1) || use["tpmUsed"] != float64(120) || use["inFlight"] != float64(1) {
		t.Fatalf("usage %v", use)
	}
	l.Release()

	// clearing the overrides falls back to the gateway defaults
	upd := call(t, s.update, "PUT", "/api/v1/keys/"+id, `{"name":"k2"}`, map[string]string{"keyId": id})
	def := ratelimit.DefaultConfig().KeyDefault
	eff = upd["effectiveLimits"].(map[string]interface{})
	if upd["rateLimitPerMinute"] != nil || eff["rpm"] != float64(def.RPM) || eff["rpmIsDefault"] != true {
		t.Fatalf("defaults not applied: %v", upd)
	}

	// listing carries the same fields
	list := call(t, s.list, "GET", "/api/v1/keys", "", nil)
	row := list["list"].([]interface{})[0].(map[string]interface{})
	if row["effectiveLimits"] == nil || row["usage"] == nil {
		t.Fatalf("list row %v", row)
	}
}

func TestKeyLimitsValidationAndRegenerateKeepsThem(t *testing.T) {
	s := newKeySvc(t)
	for _, body := range []string{`{"name":"k","rateLimitPerMinute":-1}`, `{"name":"k","maxConcurrency":-3}`, `{"name":"k","tokenLimitPerMinute":999999999999}`} {
		if r := call(t, s.create, "POST", "/api/v1/keys", body, nil); r["_code"] == float64(200) {
			t.Fatalf("accepted %s", body)
		}
	}
	created := call(t, s.create, "POST", "/api/v1/keys", `{"name":"k","tokenLimitPerMinute":777,"maxConcurrency":2}`, nil)
	id := created["id"].(string)
	regen := call(t, s.regenerate, "POST", "/api/v1/keys/"+id+"/regenerate", "", map[string]string{"keyId": id})
	if regen["tokenLimitPerMinute"] != float64(777) || regen["maxConcurrency"] != float64(2) || regen["id"] == id {
		t.Fatalf("regenerate lost limits: %v", regen)
	}
}
