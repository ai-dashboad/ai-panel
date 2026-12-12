package system

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// fakeUpdater records calls and serves a canned /v1/status.
type fakeUpdater struct {
	srv        *httptest.Server
	upgradeHit int32
	lastBody   atomic.Value
	lastAuth   atomic.Value
	statusHits int32
	upgradeRC  int
	status     string
}

func newFakeUpdater(t *testing.T) *fakeUpdater {
	f := &fakeUpdater{upgradeRC: http.StatusAccepted, status: `{"state":"idle","logs":[]}`}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.lastAuth.Store(r.Header.Get("Authorization"))
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/upgrade":
			atomic.AddInt32(&f.upgradeHit, 1)
			b, _ := io.ReadAll(r.Body)
			f.lastBody.Store(string(b))
			w.WriteHeader(f.upgradeRC)
			_, _ = w.Write([]byte(`{"error":"bad thing"}`))
		case "GET /v1/status":
			atomic.AddInt32(&f.statusHits, 1)
			_, _ = w.Write([]byte(f.status))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func updaterSvc(f *fakeUpdater) *VersionService {
	s := newSvc("0.1.0", "http://127.0.0.1:1")
	s.UpdaterURL = f.srv.URL
	s.UpdaterToken = "tok-updater"
	return s
}

func TestUpgradeForwardsToUpdater(t *testing.T) {
	f := newFakeUpdater(t)
	s := updaterSvc(f)

	rec := httptest.NewRecorder()
	s.upgrade(rec, httptest.NewRequest("POST", "/api/v1/admin/system/upgrade", nil))
	if rec.Code != 401 {
		t.Fatalf("anon: %d", rec.Code)
	}
	if atomic.LoadInt32(&f.upgradeHit) != 0 {
		t.Fatal("anonymous caller reached the updater")
	}

	rec = httptest.NewRecorder()
	s.upgrade(rec, adminReq("POST", "/api/v1/admin/system/upgrade"))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("admin: %d %s", rec.Code, rec.Body.String())
	}
	if got := f.lastAuth.Load(); got != "Bearer tok-updater" {
		t.Fatalf("auth header %v", got)
	}
	if got := f.lastBody.Load(); got != `{"version":""}` {
		t.Fatalf("body %v", got)
	}

	// explicit version is forwarded
	req := adminReq("POST", "/api/v1/admin/system/upgrade")
	req.Body = io.NopCloser(strings.NewReader(`{"version":"0.4.2"}`))
	rec = httptest.NewRecorder()
	s.upgrade(rec, req)
	if rec.Code != http.StatusAccepted || f.lastBody.Load() != `{"version":"0.4.2"}` {
		t.Fatalf("explicit version: %d %v", rec.Code, f.lastBody.Load())
	}

	// injection attempts never leave the gateway
	hits := atomic.LoadInt32(&f.upgradeHit)
	for _, v := range []string{"x;rm -rf /", "a b", "$(id)", "../etc", "-rf", strings.Repeat("a", 200)} {
		req := adminReq("POST", "/api/v1/admin/system/upgrade")
		b, _ := json.Marshal(map[string]string{"version": v})
		req.Body = io.NopCloser(strings.NewReader(string(b)))
		rec = httptest.NewRecorder()
		s.upgrade(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("version %q: got %d", v, rec.Code)
		}
	}
	if atomic.LoadInt32(&f.upgradeHit) != hits {
		t.Fatal("invalid version reached the updater")
	}
}

func TestUpgradeUpdaterErrors(t *testing.T) {
	f := newFakeUpdater(t)
	s := updaterSvc(f)
	cases := map[int]int{409: 409, 400: 400, 401: 502, 403: 502, 500: 502}
	for upstream, want := range cases {
		f.upgradeRC = upstream
		rec := httptest.NewRecorder()
		s.upgrade(rec, adminReq("POST", "/x"))
		if rec.Code != want {
			t.Errorf("updater %d → got %d want %d", upstream, rec.Code, want)
		}
		if strings.Contains(rec.Body.String(), "tok-updater") {
			t.Error("token leaked")
		}
	}
	// updater down
	s.UpdaterURL = "http://127.0.0.1:1"
	rec := httptest.NewRecorder()
	s.upgrade(rec, adminReq("POST", "/x"))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("unreachable: %d", rec.Code)
	}
}

func TestUpgradeStatusProxy(t *testing.T) {
	f := newFakeUpdater(t)
	f.status = `{"state":"rolled_back","error":"crash loop","containerLogs":["boom"],"logs":["a"]}`
	s := updaterSvc(f)

	rec := httptest.NewRecorder()
	s.upgradeStatus(rec, httptest.NewRequest("GET", "/api/v1/admin/system/upgrade/status", nil))
	if rec.Code != 401 || atomic.LoadInt32(&f.statusHits) != 0 {
		t.Fatalf("anon: %d hits=%d", rec.Code, f.statusHits)
	}
	rec = httptest.NewRecorder()
	s.upgradeStatus(rec, adminReq("GET", "/api/v1/admin/system/upgrade/status"))
	if rec.Code != 200 {
		t.Fatalf("admin: %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data map[string]interface{} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Data["state"] != "rolled_back" || env.Data["backend"] != "updater" || env.Data["containerLogs"] == nil {
		t.Fatalf("data: %v", env.Data)
	}

	// not configured / demo
	bare := newSvc("0.1.0", "http://127.0.0.1:1")
	rec = httptest.NewRecorder()
	bare.upgradeStatus(rec, adminReq("GET", "/x"))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("not configured: %d", rec.Code)
	}
	s.Mode = "demo"
	rec = httptest.NewRecorder()
	s.upgradeStatus(rec, adminReq("GET", "/x"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("demo: %d", rec.Code)
	}
}

func TestInfoReflectsUpdaterState(t *testing.T) {
	f := newFakeUpdater(t)
	f.status = `{"state":"rolled_back","error":"crash loop: restarted 3 time(s)\nsecond line","startedAt":"2026-01-01T00:00:00Z","finishedAt":"2026-01-01T00:01:00Z",
		"from":{"version":"0.4.2","imageId":"sha256:aa"},"to":{"version":"0.4.3"},"containerLogs":["SECRET LOG"],"logs":["SECRET LINE"]}`
	s := updaterSvc(f)
	s.CheckEnabled = false
	info := s.Info(context.Background())
	if info.UpgradeState != "rolled_back" || info.UpgradeBackend != "updater" || info.UpgradeFrom != "0.4.2" || info.UpgradeTo != "0.4.3" {
		t.Fatalf("info: %+v", info)
	}
	if info.UpgradeMessage != "crash loop: restarted 3 time(s)" {
		t.Fatalf("message %q", info.UpgradeMessage)
	}
	b, _ := json.Marshal(info)
	if strings.Contains(string(b), "SECRET") {
		t.Fatal("public version payload leaks updater logs")
	}
	// cached: a burst of public requests does not hammer the updater
	for i := 0; i < 20; i++ {
		s.Info(context.Background())
	}
	if n := atomic.LoadInt32(&f.statusHits); n != 1 {
		t.Fatalf("updater hit %d times", n)
	}
	// idle => no state
	s2 := updaterSvc(newFakeUpdater(t))
	s2.CheckEnabled = false
	if st := s2.Info(context.Background()).UpgradeState; st != "" {
		t.Fatalf("idle should be empty, got %q", st)
	}
	// updater down => degrades silently
	s3 := newSvc("0.1.0", "http://127.0.0.1:1")
	s3.CheckEnabled = false
	s3.UpdaterURL = "http://127.0.0.1:1"
	if info := s3.Info(context.Background()); info.UpgradeState != "" || !info.UpgradeSupported {
		t.Fatalf("down: %+v", info)
	}
}

func TestLegacyTokenFallbackEnv(t *testing.T) {
	t.Setenv("AI_PANEL_UPDATER_URL", "http://updater:8080/")
	t.Setenv("WATCHTOWER_HTTP_API_TOKEN", "legacy-token")
	s := NewVersionService(nil, BuildInfo{Version: "1.0.0"})
	if s.UpdaterURL != "http://updater:8080" || s.UpdaterToken != "legacy-token" || s.backend() != "updater" {
		t.Fatalf("%+v", s)
	}
	t.Setenv("AI_PANEL_UPDATER_TOKEN", "new-token")
	if NewVersionService(nil, BuildInfo{}).UpdaterToken != "new-token" {
		t.Fatal("new token must win")
	}
	t.Setenv("AI_PANEL_UPDATER_URL", "")
	t.Setenv("WATCHTOWER_HTTP_API_URL", "http://watchtower:8080/v1/update")
	if NewVersionService(nil, BuildInfo{}).backend() != "watchtower" {
		t.Fatal("legacy watchtower must remain supported")
	}
}
