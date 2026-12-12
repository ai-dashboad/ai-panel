package system

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"v1.2.3", "1.2.3", 0},
		{"1.2.4", "1.2.3", 1},
		{"1.10.0", "1.9.9", 1},
		{"2.0.0", "10.0.0", -1},
		{"1.0.0", "1.0.0-rc.1", 1},
		{"1.0.0-rc.1", "1.0.0-rc.2", -1},
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},
		{"1.0.0-alpha.1", "1.0.0-alpha.beta", -1},
		{"1.0.0-rc.11", "1.0.0-rc.2", 1},
		{"1.0.0+build5", "1.0.0", 0},
		{"dev", "1.0.0", 0},
		{"garbage", "1.0.0", 0},
	}
	for _, c := range cases {
		if got := CompareSemver(c.a, c.b); got != c.want {
			t.Errorf("CompareSemver(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func fakeGitHub(t *testing.T, tag string, hits *int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(hits, 1)
		if r.URL.Path != "/repos/o/r/releases/latest" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"tag_name": tag, "html_url": "https://example.test/rel", "body": "notes\r\n- a",
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newSvc(version, apiBase string) *VersionService {
	return &VersionService{
		Build: BuildInfo{Version: version, Commit: "abc"}, Repo: "o/r", APIBase: apiBase, CheckEnabled: true,
	}
}

func TestInfoUpdateAvailableAndCache(t *testing.T) {
	var hits int32
	gh := fakeGitHub(t, "v0.3.0", &hits)
	s := newSvc("0.2.0", gh.URL)
	for i := 0; i < 3; i++ {
		info := s.Info(context.Background())
		if !info.UpdateAvailable || info.LatestVersion != "0.3.0" || info.ReleaseURL == "" {
			t.Fatalf("unexpected info: %+v", info)
		}
		if info.ReleaseNotes != "notes\n- a" {
			t.Fatalf("notes not normalised: %q", info.ReleaseNotes)
		}
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Fatalf("expected 1 upstream hit (cached), got %d", n)
	}
}

func TestInfoUpToDateAndDev(t *testing.T) {
	var hits int32
	gh := fakeGitHub(t, "v0.2.0", &hits)
	if info := newSvc("0.2.0", gh.URL).Info(context.Background()); info.UpdateAvailable {
		t.Fatal("same version must not be an update")
	}
	if info := newSvc("0.3.0", gh.URL).Info(context.Background()); info.UpdateAvailable {
		t.Fatal("newer local must not be an update")
	}
	if info := newSvc("dev", gh.URL).Info(context.Background()); info.UpdateAvailable {
		t.Fatal("dev builds never claim an update")
	}
}

func TestCheckDisabledMakesNoRequests(t *testing.T) {
	var hits int32
	gh := fakeGitHub(t, "v9.9.9", &hits)
	s := newSvc("0.1.0", gh.URL)
	s.CheckEnabled = false
	info := s.Info(context.Background())
	if info.UpdateAvailable || info.LatestVersion != "" || atomic.LoadInt32(&hits) != 0 {
		t.Fatalf("disabled check leaked: %+v hits=%d", info, hits)
	}
}

func TestUpstreamFailureDoesNotBreak(t *testing.T) {
	var hits int32
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		http.Error(w, "boom", 500)
	}))
	defer bad.Close()
	s := newSvc("0.1.0", bad.URL)
	start := time.Now()
	for i := 0; i < 3; i++ {
		info := s.Info(context.Background())
		if info.UpdateAvailable || info.Version != "0.1.0" {
			t.Fatalf("bad info: %+v", info)
		}
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("failure path too slow")
	}
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("failure should be negatively cached, hits=%d", hits)
	}
	// unreachable server
	s2 := newSvc("0.1.0", "http://127.0.0.1:1")
	if info := s2.Info(context.Background()); info.UpdateAvailable {
		t.Fatal("unexpected update")
	}
}

func TestPrereleaseIgnored(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"tag_name": "v9.0.0", "prerelease": true})
	}))
	defer srv.Close()
	if info := newSvc("0.1.0", srv.URL).Info(context.Background()); info.UpdateAvailable {
		t.Fatal("prerelease must be ignored")
	}
}

func adminReq(method, path string) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	ctx := context.WithValue(r.Context(), mw.CtxUserID, int64(1))
	ctx = context.WithValue(ctx, mw.CtxRole, "admin")
	return r.WithContext(ctx)
}

func TestUpgradeHandler(t *testing.T) {
	called := make(chan string, 2)
	wt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called <- r.Method + " " + r.Header.Get("Authorization")
		w.WriteHeader(200)
	}))
	defer wt.Close()

	s := newSvc("0.1.0", "http://127.0.0.1:1")
	s.WatchtowerURL = wt.URL + "/v1/update"
	s.WatchtowerToken = "tok"
	s.upgradeGrace = 10 * time.Millisecond

	// not admin -> rejected, watchtower untouched
	rec := httptest.NewRecorder()
	s.upgrade(rec, httptest.NewRequest("POST", "/api/v1/admin/system/upgrade", nil))
	if rec.Code != 401 {
		t.Fatalf("anon: got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	s.upgrade(rec, adminReq("POST", "/api/v1/admin/system/upgrade"))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("admin: got %d body=%s", rec.Code, rec.Body.String())
	}
	select {
	case got := <-called:
		if got != "POST Bearer tok" {
			t.Fatalf("watchtower got %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("watchtower was not called")
	}
	if st := s.Info(context.Background()).UpgradeState; st != "running" && st != "unchanged" {
		t.Fatalf("unexpected state %q", st)
	}
	deadline := time.Now().Add(2 * time.Second)
	for s.Info(context.Background()).UpgradeState != "unchanged" {
		if time.Now().After(deadline) {
			t.Fatal("state never became unchanged (process survived => nothing replaced)")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestUpgradeFailureReported(t *testing.T) {
	wt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer wt.Close()
	s := newSvc("0.1.0", "http://127.0.0.1:1")
	s.WatchtowerURL = wt.URL
	rec := httptest.NewRecorder()
	s.upgrade(rec, adminReq("POST", "/x"))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("got %d", rec.Code)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		info := s.Info(context.Background())
		if info.UpgradeState == "failed" && info.UpgradeMessage != "" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("failure not surfaced: %+v", info)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestUpgradeNotConfiguredAndDemo(t *testing.T) {
	s := newSvc("0.1.0", "http://127.0.0.1:1")
	rec := httptest.NewRecorder()
	s.upgrade(rec, adminReq("POST", "/x"))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("got %d", rec.Code)
	}
	var env struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Code != 501 || env.Message == "" {
		t.Fatalf("bad envelope: %+v", env)
	}

	s.Mode = "demo"
	s.WatchtowerURL = "http://127.0.0.1:1/v1/update"
	rec = httptest.NewRecorder()
	s.upgrade(rec, adminReq("POST", "/x"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("demo: got %d", rec.Code)
	}
	if s.Info(context.Background()).UpgradeSupported {
		t.Fatal("demo must not advertise upgrade support")
	}
}

func TestAdminForceRefresh(t *testing.T) {
	var hits int32
	gh := fakeGitHub(t, "v0.3.0", &hits)
	s := newSvc("0.2.0", gh.URL)
	s.Info(context.Background())

	// anonymous ?refresh=1 must not bypass the cache
	rec := httptest.NewRecorder()
	s.getVersion(rec, httptest.NewRequest("GET", "/api/v1/system/version?refresh=1", nil))
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("anonymous refresh hit upstream: %d", hits)
	}
	// admin refresh is throttled (cache younger than 1 minute stays)
	rec = httptest.NewRecorder()
	s.getVersion(rec, adminReq("GET", "/api/v1/system/version?refresh=1"))
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("throttle failed: %d", hits)
	}
	// once the cache is old enough, admin refresh re-fetches
	s.mu.Lock()
	s.cache.CheckedAt = time.Now().Add(-2 * time.Minute)
	s.mu.Unlock()
	rec = httptest.NewRecorder()
	s.getVersion(rec, adminReq("GET", "/api/v1/system/version?refresh=1"))
	if atomic.LoadInt32(&hits) != 2 {
		t.Fatalf("admin refresh did not re-fetch: %d", hits)
	}
}

// After the gateway itself is upgraded, a cached "latest" that is older than the running build must be
// refreshed well before the 6 h TTL, otherwise the console keeps advertising an outdated latest version.
func TestStaleLatestOlderThanRunningBuildRefreshes(t *testing.T) {
	var hits int32
	gh := fakeGitHub(t, "v0.5.1", &hits)
	s := newSvc("0.5.1", gh.URL)
	s.cache = &latestRelease{Version: "0.5.0", OK: true, CheckedAt: time.Now().Add(-time.Hour)}

	_ = s.Info(context.Background()) // serves the stale value, kicks off a background refresh
	deadline := time.Now().Add(3 * time.Second)
	for atomic.LoadInt32(&hits) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if atomic.LoadInt32(&hits) == 0 {
		t.Fatal("expected a refresh because cached latest (0.5.0) is older than the running build (0.5.1)")
	}
	for i := 0; i < 50 && s.Info(context.Background()).LatestVersion != "0.5.1"; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if got := s.Info(context.Background()).LatestVersion; got != "0.5.1" {
		t.Fatalf("latest after refresh = %q", got)
	}
	n := atomic.LoadInt32(&hits)
	for i := 0; i < 5; i++ {
		s.Info(context.Background())
	}
	if atomic.LoadInt32(&hits) != n {
		t.Fatal("refresh must not repeat once the cache is current")
	}
}
