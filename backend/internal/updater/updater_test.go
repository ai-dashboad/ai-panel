package updater

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---- a tiny fake docker daemon ------------------------------------------------------------------

type fakeImage struct {
	id       string
	version  string
	behavior string // good | crash | unhealthy | wrongversion
}

type fakeContainer struct {
	id       string
	imageID  string
	restarts int
	health   string
}

type fakeDocker struct {
	mu         sync.Mutex
	t          *testing.T
	images     map[string]fakeImage // by image id
	tags       map[string]string    // ref -> image id
	registry   map[string]string    // ref -> image id served by `pull`
	container  *fakeContainer
	seq        int
	calls      []string
	failBackup bool
	pullErr    error
	stopped    bool
	versionOf  map[string]string // image id -> version reported by the running gateway
}

func newFake(t *testing.T) *fakeDocker {
	f := &fakeDocker{t: t, images: map[string]fakeImage{}, tags: map[string]string{}, registry: map[string]string{}}
	f.images["sha256:old"] = fakeImage{id: "sha256:old", version: "1.0.0", behavior: "good"}
	f.tags["gw:latest"] = "sha256:old"
	f.registry["gw:latest"] = "sha256:old"
	f.container = &fakeContainer{id: "c1", imageID: "sha256:old", health: "healthy"}
	return f
}

func (f *fakeDocker) addImage(id, version, behavior string) {
	f.images[id] = fakeImage{id: id, version: version, behavior: behavior}
}

func (f *fakeDocker) called(sub string) int {
	n := 0
	for _, c := range f.calls {
		if strings.Contains(c, sub) {
			n++
		}
	}
	return n
}

func (f *fakeDocker) RunCombined(ctx context.Context, env []string, name string, args ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "docker "+strings.Join(args, " "))
	if args[0] == "logs" {
		return "starting\nFATAL: simulated crash JWT_SECRET=supersecretvalue\n", nil
	}
	return "", nil
}

func (f *fakeDocker) Run(ctx context.Context, env []string, name string, args ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	line := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, line)
	switch args[0] {
	case "inspect":
		c := f.container
		if c == nil {
			return "", errors.New("Error: No such container")
		}
		f.tick()
		img := f.images[c.imageID]
		running := img.behavior != "crash"
		status := "running"
		if !running {
			status = "exited"
		}
		health := c.health
		if img.behavior == "unhealthy" {
			health = "starting"
		}
		v := map[string]any{
			"Id": c.id, "Image": c.imageID, "RestartCount": c.restarts,
			"State":  map[string]any{"Status": status, "Running": running, "ExitCode": 3, "Health": map[string]any{"Status": health}},
			"Config": map[string]any{"Image": "gw:latest", "Env": []string{"DATABASE_DRIVER=sqlite"}},
			"Mounts": []any{map[string]any{"Type": "volume", "Name": "vol", "Destination": "/data"}},
		}
		b, _ := json.Marshal([]any{v})
		return string(b), nil
	case "image":
		switch args[1] {
		case "inspect":
			id := args[2]
			if !strings.HasPrefix(id, "sha256:") {
				id = f.tags[id]
			}
			img, ok := f.images[id]
			if !ok {
				return "", errors.New("Error: No such image")
			}
			b, _ := json.Marshal([]any{map[string]any{
				"Id": img.id, "RepoDigests": []string{"gw@" + strings.Replace(img.id, "sha256:", "sha256:d-", 1)},
				"Config": map[string]any{"Labels": map[string]string{"org.opencontainers.image.version": img.version}},
			}})
			return string(b), nil
		case "ls":
			var out []string
			for ref := range f.tags {
				if strings.HasPrefix(ref, "gw:") {
					out = append(out, strings.TrimPrefix(ref, "gw:"))
				}
			}
			return strings.Join(out, "\n"), nil
		case "rm":
			delete(f.tags, args[2])
			return "", nil
		}
	case "tag":
		src := args[1]
		if !strings.HasPrefix(src, "sha256:") {
			src = f.tags[src]
		}
		f.tags[args[2]] = src
		return "", nil
	case "run":
		if f.failBackup {
			return "", errors.New("tar: disk full")
		}
		for i, a := range args {
			if a == "czf" {
				_ = os.WriteFile(filepath.Join(f.dir(), "backups", strings.TrimPrefix(args[i+1], "/backup/")), []byte("tgz"), 0o600)
			}
		}
		return "", nil
	case "compose":
		// compose --project-directory DIR <sub> ...
		sub := args[3]
		switch sub {
		case "config":
			ref := "gw:latest"
			for _, e := range env {
				if v, ok := strings.CutPrefix(e, "AI_PANEL_VERSION="); ok {
					ref = "gw:" + v
				}
			}
			return `{"services":{"gateway":{"image":"` + ref + `"}}}`, nil
		case "pull":
			if f.pullErr != nil {
				return "", f.pullErr
			}
			ref := "gw:latest"
			for _, e := range env {
				if v, ok := strings.CutPrefix(e, "AI_PANEL_VERSION="); ok {
					ref = "gw:" + v
				}
			}
			id, ok := f.registry[ref]
			if !ok {
				return "", errors.New("manifest unknown")
			}
			f.tags[ref] = id
			return "", nil
		case "stop":
			f.stopped = true
			return "", nil
		case "start":
			f.stopped = false
			return "", nil
		case "up":
			ref := "gw:latest"
			for _, e := range env {
				if v, ok := strings.CutPrefix(e, "AI_PANEL_VERSION="); ok {
					ref = "gw:" + v
				}
			}
			id := f.tags[ref]
			if f.container == nil || f.container.imageID != id || f.stopped {
				f.seq++
				f.container = &fakeContainer{id: fmt.Sprintf("c%d", f.seq+1), imageID: id, health: "healthy"}
				f.stopped = false
			}
			return "", nil
		}
	}
	return "", fmt.Errorf("fake docker: unhandled %s", line)
}

var fakeDirs sync.Map

func (f *fakeDocker) dir() string { v, _ := fakeDirs.Load(f.t); return v.(string) }

// tick simulates a crash-looping container: every inspect shows another restart.
func (f *fakeDocker) tick() {
	if f.container != nil && f.images[f.container.imageID].behavior == "crash" {
		f.container.restarts++
	}
}

type fakeProbe struct{ f *fakeDocker }

func (p fakeProbe) Healthz(ctx context.Context) (int, error) {
	p.f.mu.Lock()
	defer p.f.mu.Unlock()
	if p.f.container == nil {
		return 0, errors.New("refused")
	}
	switch p.f.images[p.f.container.imageID].behavior {
	case "crash":
		return 0, errors.New("refused")
	case "unhealthy":
		return 500, nil
	}
	return 200, nil
}

func (p fakeProbe) Version(ctx context.Context) (string, error) {
	p.f.mu.Lock()
	defer p.f.mu.Unlock()
	img := p.f.images[p.f.container.imageID]
	if img.behavior == "wrongversion" {
		return "9.9.9", nil
	}
	return img.version, nil
}

func newTestUpdater(t *testing.T, f *fakeDocker) *Updater {
	t.Helper()
	dir := t.TempDir()
	fakeDirs.Store(t, dir)
	if err := os.MkdirAll(filepath.Join(dir, "backups"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("A=1\nAI_PANEL_VERSION=latest\nB=2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		Token: strings.Repeat("t", 20), ProjectDir: dir, StatePath: filepath.Join(dir, "state.json"),
		Service: "gateway", Container: "ai-panel-gateway", GatewayURL: "http://x", Policy: "auto",
		Interval: time.Hour, Backup: true, BackupKeep: 2, Health: 3 * time.Second, Stable: 150 * time.Millisecond,
		StopTimeout: time.Second, KeepTags: 1,
	}
	store, err := OpenStore(cfg.StatePath, cfg.Token)
	if err != nil {
		t.Fatal(err)
	}
	u := New(cfg, f, store)
	u.Probe = fakeProbe{f}
	u.Poll = 10 * time.Millisecond
	u.NonOK = 150 * time.Millisecond
	return u
}

func runSync(t *testing.T, u *Updater, req Request) State {
	t.Helper()
	st, err := u.Run(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// ---- scenarios ----------------------------------------------------------------------------------

func TestUnchangedDoesNotTouchContainer(t *testing.T) {
	f := newFake(t)
	u := newTestUpdater(t, f)
	if st := runSync(t, u, Request{}); st != StateUnchanged {
		t.Fatalf("state %s", st)
	}
	if f.called("compose --project-directory") > 0 && f.called(" up ") != 0 || f.called(" stop ") != 0 {
		t.Fatalf("container was touched: %v", f.calls)
	}
	if f.container.id != "c1" {
		t.Fatal("container replaced")
	}
	if got := u.Store.Snapshot().State; got != StateUnchanged {
		t.Fatalf("persisted %s", got)
	}
}

func TestGoodUpgrade(t *testing.T) {
	f := newFake(t)
	f.addImage("sha256:new", "1.1.0", "good")
	f.registry["gw:latest"] = "sha256:new"
	u := newTestUpdater(t, f)
	if st := runSync(t, u, Request{}); st != StateUpgraded {
		t.Fatalf("state %s: %+v", st, u.Store.Snapshot())
	}
	s := u.Store.Snapshot()
	if s.From.Version != "1.0.0" || s.To.Version != "1.1.0" || s.Backup == "" || s.FinishedAt == nil {
		t.Fatalf("status: %+v", s)
	}
	if f.container.imageID != "sha256:new" {
		t.Fatal("not switched")
	}
	if f.called("rollback-") == 0 {
		t.Fatal("no rollback tag created")
	}
	if _, err := os.Stat(filepath.Join(u.Cfg.ProjectDir, "backups", s.Backup)); err != nil {
		t.Fatal("backup file missing")
	}
}

func TestCrashLoopRollsBackFast(t *testing.T) {
	f := newFake(t)
	f.addImage("sha256:bad", "1.1.0", "crash")
	f.registry["gw:latest"] = "sha256:bad"
	u := newTestUpdater(t, f)
	u.Cfg.Health = 30 * time.Second // must fail long before this
	start := time.Now()
	if st := runSync(t, u, Request{}); st != StateRolledBack {
		t.Fatalf("state %s: %+v", st, u.Store.Snapshot())
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("crash loop not detected quickly: %s", time.Since(start))
	}
	s := u.Store.Snapshot()
	if !strings.Contains(s.Error, "crash loop") {
		t.Fatalf("error %q", s.Error)
	}
	if f.container.imageID != "sha256:old" || f.tags["gw:latest"] != "sha256:old" {
		t.Fatalf("not rolled back: container=%s tag=%s", f.container.imageID, f.tags["gw:latest"])
	}
	if len(s.ContainerLogs) == 0 || strings.Contains(strings.Join(s.ContainerLogs, "\n"), "supersecretvalue") {
		t.Fatalf("container logs missing or leaking secret: %v", s.ContainerLogs)
	}
	if len(s.BadImages) != 1 || s.BadImages[0].ImageID != "sha256:bad" {
		t.Fatalf("bad image not recorded: %+v", s.BadImages)
	}

	// the periodic run must not retry the known-bad image, and must not erase the rolled_back result
	before := f.container.id
	if st := runSync(t, u, Request{Trigger: "auto"}); st != StateUnchanged {
		t.Fatalf("auto run: %s", st)
	}
	if f.container.id != before {
		t.Fatal("auto run touched the container for a known-bad image")
	}
	if f.tags["gw:latest"] != "sha256:old" {
		t.Fatal("tag left on the bad image")
	}
	if got := u.Store.Snapshot(); got.State != StateRolledBack || got.LastCheckAt == nil {
		t.Fatalf("auto no-op overwrote the visible result: %+v", got.State)
	}
	// a manual retry is allowed
	if st := runSync(t, u, Request{Trigger: "manual"}); st != StateRolledBack {
		t.Fatalf("manual retry: %s", st)
	}
}

func TestHealthz500AndVersionMismatchRollBack(t *testing.T) {
	for _, behavior := range []string{"unhealthy", "wrongversion"} {
		t.Run(behavior, func(t *testing.T) {
			f := newFake(t)
			f.addImage("sha256:bad", "1.1.0", behavior)
			f.registry["gw:latest"] = "sha256:bad"
			u := newTestUpdater(t, f)
			if st := runSync(t, u, Request{}); st != StateRolledBack {
				t.Fatalf("state %s: %+v", st, u.Store.Snapshot())
			}
			if f.container.imageID != "sha256:old" {
				t.Fatal("not rolled back")
			}
		})
	}
}

func TestRollbackFailureIsFailed(t *testing.T) {
	f := newFake(t)
	f.addImage("sha256:bad", "1.1.0", "crash")
	f.images["sha256:old"] = fakeImage{id: "sha256:old", version: "1.0.0", behavior: "crash"} // old one is broken too
	f.registry["gw:latest"] = "sha256:bad"
	u := newTestUpdater(t, f)
	if st := runSync(t, u, Request{}); st != StateFailed {
		t.Fatalf("state %s", st)
	}
	if e := u.Store.Snapshot().Error; !strings.Contains(e, "ai-panel upgrade") {
		t.Fatalf("no manual instructions: %q", e)
	}
}

func TestBackupFailureAbortsAndRestarts(t *testing.T) {
	f := newFake(t)
	f.addImage("sha256:new", "1.1.0", "good")
	f.registry["gw:latest"] = "sha256:new"
	f.failBackup = true
	u := newTestUpdater(t, f)
	if st := runSync(t, u, Request{}); st != StateFailed {
		t.Fatalf("state %s", st)
	}
	if f.container.imageID != "sha256:old" || f.stopped {
		t.Fatalf("gateway not restored: image=%s stopped=%v", f.container.imageID, f.stopped)
	}
	if f.tags["gw:latest"] != "sha256:old" {
		t.Fatal("tag not restored after abort")
	}
}

func TestExplicitVersionPersistsEnv(t *testing.T) {
	f := newFake(t)
	f.addImage("sha256:v2", "2.0.0", "good")
	f.registry["gw:2.0.0"] = "sha256:v2"
	u := newTestUpdater(t, f)
	u.Cfg.Backup = false
	if st := runSync(t, u, Request{Version: "2.0.0"}); st != StateUpgraded {
		t.Fatalf("state %s: %+v", st, u.Store.Snapshot())
	}
	b, _ := os.ReadFile(filepath.Join(u.Cfg.ProjectDir, ".env"))
	if string(b) != "A=1\nAI_PANEL_VERSION=2.0.0\nB=2\n" {
		t.Fatalf(".env: %q", b)
	}
	if st, err := u.Run(context.Background(), Request{Version: "1.0.0;rm -rf /"}); err == nil {
		t.Fatalf("bad tag accepted (%s)", st)
	}
}

func TestPullFailureAutoIsQuiet(t *testing.T) {
	f := newFake(t)
	f.pullErr = errors.New("registry down")
	u := newTestUpdater(t, f)
	if st := runSync(t, u, Request{}); st != StateFailed {
		t.Fatalf("manual pull failure should be failed, got %s", st)
	}
	runSync(t, u, Request{Trigger: "auto"})
	if got := u.Store.Snapshot().State; got != StateFailed { // previous visible result restored, not replaced by a new failure
		t.Fatalf("got %s", got)
	}
}

func TestConcurrentStartIsBusy(t *testing.T) {
	f := newFake(t)
	f.addImage("sha256:new", "1.1.0", "good")
	f.registry["gw:latest"] = "sha256:new"
	u := newTestUpdater(t, f)
	u.Cfg.Stable = 400 * time.Millisecond
	if err := u.Start(Request{}); err != nil {
		t.Fatal(err)
	}
	if err := u.Start(Request{}); !errors.Is(err, ErrBusy) {
		t.Fatalf("second start: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for u.Busy() {
		if time.Now().After(deadline) {
			t.Fatal("never finished")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := u.Store.Snapshot().State; got != StateUpgraded {
		t.Fatalf("state %s", got)
	}
}

func TestStatePersistsAndInterruptedRunIsFailed(t *testing.T) {
	f := newFake(t)
	u := newTestUpdater(t, f)
	runSync(t, u, Request{})
	s2, err := OpenStore(u.Cfg.StatePath, u.Cfg.Token)
	if err != nil || s2.Snapshot().State != StateUnchanged {
		t.Fatalf("reload: %v %+v", err, s2.Snapshot().State)
	}
	u.Store.SetState(StatePulling) // simulate a crash mid-upgrade
	s3, err := OpenStore(u.Cfg.StatePath, u.Cfg.Token)
	if err != nil {
		t.Fatal(err)
	}
	got := s3.Snapshot()
	if got.State != StateFailed || !strings.Contains(got.Error, "restarted") {
		t.Fatalf("interrupted run: %+v", got)
	}
}

func TestHTTPAPI(t *testing.T) {
	f := newFake(t)
	f.addImage("sha256:new", "1.1.0", "good")
	f.registry["gw:latest"] = "sha256:new"
	u := newTestUpdater(t, f)
	srv := httptest.NewServer(u.Handler())
	defer srv.Close()
	do := func(method, path, auth, body string) (int, string) {
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewBufferString(body))
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		return resp.StatusCode, buf.String()
	}
	tok := "Bearer " + u.Cfg.Token
	if c, _ := do("GET", "/v1/status", "", ""); c != 401 {
		t.Fatalf("anon status: %d", c)
	}
	if c, _ := do("POST", "/v1/upgrade", "Bearer nope", ""); c != 401 {
		t.Fatalf("bad token upgrade: %d", c)
	}
	if c, _ := do("GET", "/healthz", "", ""); c != 200 {
		t.Fatalf("healthz: %d", c)
	}
	if c, _ := do("POST", "/v1/upgrade", tok, `{"version":"a b"}`); c != 400 {
		t.Fatalf("bad version: %d", c)
	}
	if c, _ := do("POST", "/v1/upgrade", tok, `{`); c != 400 {
		t.Fatalf("bad json: %d", c)
	}
	if c, _ := do("POST", "/v1/upgrade", tok, ""); c != 202 {
		t.Fatalf("upgrade: %d", c)
	}
	if c, _ := do("POST", "/v1/upgrade", tok, ""); c != 409 {
		t.Fatalf("second upgrade: %d", c)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, body := do("GET", "/v1/status", tok, "")
		if c != 200 {
			t.Fatalf("status: %d", c)
		}
		if strings.Contains(body, u.Cfg.Token) {
			t.Fatal("token leaked in status")
		}
		var st Status
		_ = json.Unmarshal([]byte(body), &st)
		if st.State == StateUpgraded {
			if st.UpdaterVersion == "" || st.Policy != "auto" || len(st.Logs) == 0 {
				t.Fatalf("status view: %+v", st)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("never upgraded: %s", body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestConfigValidation(t *testing.T) {
	ok := Config{Token: strings.Repeat("x", 16), ProjectDir: "/opt/ai-panel", Service: "gateway", Container: "ai-panel-gateway", Policy: "auto", Interval: time.Minute}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mut := range map[string]func(*Config){
		"short token": func(c *Config) { c.Token = "short" },
		"relative":    func(c *Config) { c.ProjectDir = "opt" },
		"policy":      func(c *Config) { c.Policy = "yolo" },
		"container":   func(c *Config) { c.Container = "a b" },
		"interval":    func(c *Config) { c.Interval = 0 },
	} {
		c := ok
		mut(&c)
		if c.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
	for _, v := range []string{"0.4.2", "v0.4.2", "latest", "0.4", "a_b-c.1"} {
		if !ValidTag(v) {
			t.Errorf("%q should be valid", v)
		}
	}
	for _, v := range []string{"", "-x", ".x", "a b", "a;b", "a$(x)", "a/b", "a:b", strings.Repeat("a", 129)} {
		if ValidTag(v) {
			t.Errorf("%q should be invalid", v)
		}
	}
	if d, err := parseDuration("120"); err != nil || d != 120*time.Second {
		t.Errorf("parseDuration: %v %v", d, err)
	}
	if d, err := parseDuration("2m"); err != nil || d != 2*time.Minute {
		t.Errorf("parseDuration: %v %v", d, err)
	}
}

func TestRepoOf(t *testing.T) {
	cases := map[string]string{
		"ghcr.io/a/b:latest":      "ghcr.io/a/b",
		"localhost:5055/ai-panel": "localhost:5055/ai-panel",
		"localhost:5055/x:0.4.2":  "localhost:5055/x",
		"img":                     "img",
	}
	for in, want := range cases {
		if got, ok := repoOf(in); !ok || got != want {
			t.Errorf("repoOf(%q)=%q,%v", in, got, ok)
		}
	}
	if _, ok := repoOf("a/b@sha256:abc"); ok {
		t.Error("digest refs have no rollback repo")
	}
}

func TestScrub(t *testing.T) {
	s, _ := OpenStore("", "tok-abcdefghijkl")
	got := s.Scrub("auth tok-abcdefghijkl and JWT_SECRET=abc123 password: hunter2\x00")
	if strings.Contains(got, "tok-abc") || strings.Contains(got, "abc123") || strings.Contains(got, "hunter2") {
		t.Fatalf("not scrubbed: %q", got)
	}
}

func TestPruneBackups(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"ai-panel-data-20260101-000000.tar.gz", "ai-panel-data-20260102-000000.tar.gz", "ai-panel-data-20260103-000000.tar.gz", "other.txt"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600)
	}
	pruneBackups(dir, 2)
	m, _ := filepath.Glob(filepath.Join(dir, "ai-panel-data-*"))
	if len(m) != 2 || strings.Contains(strings.Join(m, ","), "20260101") {
		t.Fatalf("kept %v", m)
	}
	if _, err := os.Stat(filepath.Join(dir, "other.txt")); err != nil {
		t.Fatal("unrelated file removed")
	}
}
