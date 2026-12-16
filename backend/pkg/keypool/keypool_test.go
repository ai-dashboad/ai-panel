package keypool

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&data.Provider{}, &data.ProviderAPIKey{}); err != nil {
		t.Fatal(err)
	}
	return db
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func newTestPool(t *testing.T, o Options) (*Pool, *gorm.DB, *fakeClock) {
	t.Helper()
	db := testDB(t)
	clk := &fakeClock{t: time.Date(2026, 5, 1, 10, 0, 0, 0, time.Local)}
	o.Now = clk.now
	return New(db, o), db, clk
}

func addProvider(t *testing.T, db *gorm.DB, code, url, proto string, probe bool) data.Provider {
	t.Helper()
	p := data.Provider{ProviderCode: code, ProviderName: code, BaseURL: url, Protocol: proto, Enabled: true}
	if probe {
		p.ConfigJSON = SetProbeEnabled("", true)
	}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

func addKey(t *testing.T, db *gorm.DB, p data.Provider, name, secret string, weight, prio, rpm int, quota int64) data.ProviderAPIKey {
	t.Helper()
	sealed, _ := data.SealUpstreamKey(secret)
	k := data.ProviderAPIKey{ProviderID: p.ID, KeyName: name, KeyCipher: sealed, Enabled: true, Weight: weight, Priority: prio,
		RateLimitPerMinute: rpm, DailyQuota: quota, Status: "active", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := data.CreateProviderAPIKey(db, &k); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestMemStoreSlidingWindow(t *testing.T) {
	s := NewMemStore()
	now := time.Now()
	for i := 0; i < 3; i++ {
		if ok, _ := s.Acquire("k", 3, now.Add(time.Duration(i)*time.Second), time.Minute); !ok {
			t.Fatalf("acquire %d refused", i)
		}
	}
	ok, retry := s.Acquire("k", 3, now.Add(10*time.Second), time.Minute)
	if ok || retry < 49*time.Second || retry > 51*time.Second {
		t.Fatalf("4th must be refused with ~50s wait, got ok=%v retry=%v", ok, retry)
	}
	if ok, _ := s.Acquire("k", 3, now.Add(61*time.Second), time.Minute); !ok {
		t.Fatal("window must slide")
	}
	if ok, _ := s.Acquire("unlimited", 0, now, time.Minute); !ok {
		t.Fatal("limit 0 = unlimited")
	}
}

func TestMemStoreRecentWindowAndSuccessRate(t *testing.T) {
	s := NewMemStore()
	for i := 0; i < RecentWindow+20; i++ {
		ok := i%2 == 0
		s.Apply("k", func(st *State) { st.Recent = append(st.Recent, ok) })
	}
	st, _ := s.Load("k")
	if len(st.Recent) != RecentWindow {
		t.Fatalf("ring size %d", len(st.Recent))
	}
	r, n, ok := st.SuccessRate()
	if !ok || n != RecentWindow || r < 0.45 || r > 0.55 {
		t.Fatalf("rate=%v n=%d", r, n)
	}
	if _, _, ok := (State{}).SuccessRate(); ok {
		t.Fatal("no samples -> no rate")
	}
}

func TestBackoffAndCooldownPolicy(t *testing.T) {
	p := Policy{}.withDefaults()
	if d := p.cooldownFor(Failure{Class: ClassRateLimited, RetryAfter: 90 * time.Second}, 5, 0); d != 90*time.Second {
		t.Fatalf("Retry-After must win: %v", d)
	}
	if d := p.cooldownFor(Failure{Class: ClassRateLimited, RetryAfter: 10 * 24 * time.Hour}, 1, 0); d != time.Hour {
		t.Fatalf("Retry-After capped at 1h: %v", d)
	}
	prev := time.Duration(0)
	for n := 1; n <= 5; n++ {
		d := p.cooldownFor(Failure{Class: ClassRateLimited}, n, 0)
		if n == 1 && d != 30*time.Second {
			t.Fatalf("default 429 cooldown is 30s, got %v", d)
		}
		if n > 1 && d != 2*prev {
			t.Fatalf("429 backoff must double: %v -> %v", prev, d)
		}
		prev = d
	}
	if d := p.cooldownFor(Failure{Class: ClassRateLimited}, 50, 0); d != 10*time.Minute {
		t.Fatalf("cap: %v", d)
	}
	if d := p.cooldownFor(Failure{Class: ClassServer}, 1, 0); d != 5*time.Second {
		t.Fatalf("5xx short cooldown: %v", d)
	}
	if d := p.cooldownFor(Failure{Class: ClassServer}, 30, 0); d != 5*time.Minute {
		t.Fatalf("5xx cap: %v", d)
	}
	if ClassifyStatus(504, false) != ClassTimeout || ClassifyStatus(429, false) != ClassRateLimited ||
		ClassifyStatus(403, false) != ClassAuth || ClassifyStatus(503, false) != ClassServer || ClassifyStatus(0, false) != ClassNetwork {
		t.Fatal("classification")
	}
}

func TestPickRespectsPriorityWeightAndExclusion(t *testing.T) {
	seq := []float64{0.0, 0.99, 0.30, 0.80}
	i := 0
	pool, db, _ := newTestPool(t, Options{Rand: func() float64 { v := seq[i%len(seq)]; i++; return v }})
	p := addProvider(t, db, "p", "http://x", "openai", false)
	a := addKey(t, db, p, "a", "sk-a", 1, 0, 0, 0)
	b := addKey(t, db, p, "b", "sk-b", 3, 0, 0, 0)
	c := addKey(t, db, p, "c", "sk-c", 10, 1, 0, 0)
	// total weight 4 in tier 0: r=0.0 -> a; 0.99 -> b; 0.30 -> a (1.2<1? int(0.3*4)=1 -> b); keep simple by checking membership
	for n := 0; n < 4; n++ {
		sel, _ := pool.Pick(p, nil)
		if sel == nil || sel.KeyID == c.ID {
			t.Fatalf("tier 1 key picked while tier 0 is healthy: %+v", sel)
		}
	}
	// exclusion walks through the tier, then falls to the next tier, then runs dry
	ex := map[int64]bool{a.ID: true, b.ID: true}
	if sel, _ := pool.Pick(p, ex); sel == nil || sel.KeyID != c.ID {
		t.Fatalf("with tier 0 excluded the next tier must serve: %+v", sel)
	}
	ex[c.ID] = true
	if sel, sk := pool.Pick(p, ex); sel != nil || sk.Reason != SkipTried {
		t.Fatalf("want tried, got %+v %+v", sel, sk)
	}
}

func TestPickSkipsDisabledInvalidAndDecryptFailures(t *testing.T) {
	pool, db, _ := newTestPool(t, Options{})
	p := addProvider(t, db, "p", "http://x", "openai", false)
	off := addKey(t, db, p, "off", "sk-off", 1, 0, 0, 0)
	inv := addKey(t, db, p, "inv", "sk-inv", 1, 0, 0, 0)
	db.Model(&data.ProviderAPIKey{}).Where("id = ?", off.ID).Update("enabled", false)
	db.Model(&data.ProviderAPIKey{}).Where("id = ?", inv.ID).Update("status", "invalid")
	if sel, sk := pool.Pick(p, nil); sel != nil || sk.Reason != SkipInvalid {
		t.Fatalf("%+v %+v", sel, sk)
	}
	if pool.HasUpstreamKey(p) != true { // inv is enabled (just invalid): provider is still configured
		t.Fatal("HasUpstreamKey should only look at configured, enabled keys")
	}
	// ciphertext that cannot be opened (e.g. AI_PANEL_SECRET_KEY rotated) is skipped, never sent upstream
	db.Model(&data.ProviderAPIKey{}).Where("id = ?", inv.ID).Updates(map[string]interface{}{"status": "active", "key_cipher": "enc:v1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=="})
	if sel, _ := pool.Pick(p, nil); sel != nil {
		t.Fatalf("undecryptable key picked: %v", sel)
	}
}

func TestSelectionNeverPrintsSecret(t *testing.T) {
	s := Selection{KeyID: 3, ProviderID: 1, Name: "main", Secret: "sk-very-secret"}
	for _, out := range []string{fmt.Sprint(s), fmt.Sprintf("%v", s), fmt.Sprintf("%+v", &s), fmt.Sprintf("%#v", s), s.String()} {
		if strings.Contains(out, "sk-very-secret") && !strings.Contains(out, "Secret") {
			t.Fatalf("leak: %s", out)
		}
	}
	if strings.Contains(fmt.Sprint(s), "sk-very-secret") || strings.Contains(fmt.Sprintf("%#v", s), "sk-very-secret") {
		t.Fatal("Selection must not print its secret")
	}
}

func TestFailureStateMachineAndPersistence(t *testing.T) {
	pool, db, clk := newTestPool(t, Options{})
	p := addProvider(t, db, "p", "http://x", "openai", false)
	k := addKey(t, db, p, "a", "sk-a", 1, 0, 0, 0)
	sel, _ := pool.Pick(p, nil)
	cool := pool.ReportFailure(sel, Failure{Class: ClassRateLimited, Status: 429, RetryAfter: 45 * time.Second})
	if cool != 45*time.Second {
		t.Fatalf("cool=%v", cool)
	}
	if s2, sk := pool.Pick(p, nil); s2 != nil || sk.Reason != SkipCooldown || sk.Wait < 44*time.Second {
		t.Fatalf("%v %+v", s2, sk)
	}
	// a fresh process (new Pool, same DB) restores the persisted cooldown
	pool2 := New(db, Options{Now: clk.now})
	if s2, sk := pool2.Pick(p, nil); s2 != nil || sk.Reason != SkipCooldown {
		t.Fatalf("persisted cooldown lost after restart: %v %+v", s2, sk)
	}
	clk.t = clk.t.Add(46 * time.Second)
	sel, _ = pool.Pick(p, nil)
	if sel == nil {
		t.Fatal("must recover after cooldown")
	}
	pool.ReportSuccess(sel)
	var row data.ProviderAPIKey
	db.First(&row, k.ID)
	if row.CooldownUntil != nil || row.ConsecutiveFailures != 0 {
		t.Fatalf("success must reset persisted state: %+v", row)
	}
	st := pool.Inspect(row)
	if st.State != "ready" || st.SuccessRate == nil || *st.SuccessRate != 0.5 || st.LastErrorClass != "rate_limited" {
		t.Fatalf("%+v", st)
	}
}

func TestAuthFailuresMarkKeyInvalid(t *testing.T) {
	pool, db, clk := newTestPool(t, Options{Policy: Policy{AuthInvalidAfter: 2}})
	p := addProvider(t, db, "p", "http://x", "openai", false)
	k := addKey(t, db, p, "a", "sk-a", 1, 0, 0, 0)
	for i := 0; i < 2; i++ {
		sel, _ := pool.Pick(p, nil)
		if sel == nil {
			t.Fatalf("round %d: no key", i)
		}
		pool.ReportFailure(sel, Failure{Class: ClassAuth, Status: 401})
		clk.t = clk.t.Add(2 * time.Hour)
	}
	var row data.ProviderAPIKey
	db.First(&row, k.ID)
	if row.Status != "invalid" {
		t.Fatalf("status=%s", row.Status)
	}
	if sel, sk := pool.Pick(p, nil); sel != nil || sk.Reason != SkipInvalid {
		t.Fatalf("%v %+v", sel, sk)
	}
	// a non-auth failure in between resets the consecutive-auth counter
	pool3, db3, _ := newTestPool(t, Options{Policy: Policy{AuthInvalidAfter: 2}})
	p3 := addProvider(t, db3, "p", "http://x", "openai", false)
	addKey(t, db3, p3, "a", "sk-a", 1, 0, 0, 0)
	sel, _ := pool3.Pick(p3, nil)
	pool3.ReportFailure(sel, Failure{Class: ClassAuth})
	pool3.ReportFailure(sel, Failure{Class: ClassServer})
	pool3.ReportFailure(sel, Failure{Class: ClassAuth})
	var r3 data.ProviderAPIKey
	db3.First(&r3)
	if r3.Status == "invalid" {
		t.Fatal("auth failures must be consecutive")
	}
}

func TestLegacyKeyFallbackAndCooldown(t *testing.T) {
	pool, db, _ := newTestPool(t, Options{})
	p := addProvider(t, db, "p", "http://x", "openai", false)
	p.APIKey = "sk-legacy"
	sel, _ := pool.Pick(p, nil)
	if sel == nil || sel.KeyID != 0 || sel.Secret != "sk-legacy" {
		t.Fatalf("%+v", sel)
	}
	pool.ReportFailure(sel, Failure{Class: ClassRateLimited, RetryAfter: time.Minute})
	if s2, sk := pool.Pick(p, nil); s2 != nil || sk.Reason != SkipCooldown {
		t.Fatalf("legacy key must cool down too: %+v %+v", s2, sk)
	}
}

func TestProbeEnabledConfig(t *testing.T) {
	if ProbeEnabled(data.Provider{}) || ProbeEnabled(data.Provider{ConfigJSON: "not json"}) {
		t.Fatal("default is off")
	}
	cfg := SetProbeEnabled(`{"region":"eu"}`, true)
	if !ProbeEnabled(data.Provider{ConfigJSON: cfg}) || !strings.Contains(cfg, "region") {
		t.Fatalf("%s", cfg)
	}
	if ProbeEnabled(data.Provider{ConfigJSON: SetProbeEnabled(cfg, false)}) {
		t.Fatal("off again")
	}
}

func TestHealthIntervalEnv(t *testing.T) {
	for in, want := range map[string]time.Duration{"": 60 * time.Second, "15": 15 * time.Second, "2m": 2 * time.Minute} {
		t.Setenv(EnvHealthInterval, in)
		if d, ok := HealthInterval(); !ok || d != want {
			t.Fatalf("%q -> %v %v", in, d, ok)
		}
	}
	for _, off := range []string{"0", "off", "false"} {
		t.Setenv(EnvHealthInterval, off)
		if _, ok := HealthInterval(); ok {
			t.Fatalf("%q must disable", off)
		}
		if _, ok := ResolveHealthInterval(); ok {
			t.Fatalf("%q must disable ResolveHealthInterval", off)
		}
		// Loop goroutine still starts (idle watcher) so console can re-enable later.
		if !StartHealthLoop(context.Background(), &Pool{}) {
			t.Fatal("idle health watcher should still start when disabled")
		}
	}
}

// ---------- active probes against the mock upstream ----------

func mockServer(t *testing.T, cfg mockupstream.Config) (*mockupstream.Server, *httptest.Server) {
	m := mockupstream.New(cfg)
	ts := httptest.NewServer(m)
	t.Cleanup(ts.Close)
	return m, ts
}

func TestProbeAndCheckProvider(t *testing.T) {
	pool, db, _ := newTestPool(t, Options{})
	m, ts := mockServer(t, mockupstream.Config{APIKeys: []string{"sk-good"}})
	p := addProvider(t, db, "p", ts.URL+"/v1", "openai", true)
	good := addKey(t, db, p, "good", "sk-good", 1, 0, 0, 0)
	bad := addKey(t, db, p, "bad", "sk-bad", 1, 0, 0, 0)

	pool.CheckAll(context.Background(), nil)
	reqs := m.Requests()
	if len(reqs) != 2 {
		t.Fatalf("one GET /models per key expected, got %d", len(reqs))
	}
	for _, r := range reqs {
		if r.Method != "GET" || r.Path != "/v1/models" {
			t.Fatalf("probe must be the free GET /models, got %s %s", r.Method, r.Path)
		}
	}
	var prov data.Provider
	db.First(&prov, p.ID)
	if prov.HealthStatus != 1 || prov.HealthCheckedAt == nil {
		t.Fatalf("a reachable vendor is up even if one key is bad: %+v", prov)
	}
	var gk, bk data.ProviderAPIKey
	db.First(&gk, good.ID)
	db.First(&bk, bad.ID)
	if gk.LastCheckedAt == nil || gk.LastErrorClass != "" {
		t.Fatalf("good key: %+v", gk)
	}
	if bk.LastErrorClass != "auth" || bk.CooldownUntil == nil {
		t.Fatalf("bad key must show the auth error class: %+v", bk)
	}
}

func TestProbeIsOptIn(t *testing.T) {
	pool, db, _ := newTestPool(t, Options{})
	m, ts := mockServer(t, mockupstream.Config{})
	p := addProvider(t, db, "p", ts.URL+"/v1", "openai", false)
	addKey(t, db, p, "k", "sk-k", 1, 0, 0, 0)
	pool.CheckAll(context.Background(), nil)
	if len(m.Requests()) != 0 {
		t.Fatal("providers must be opt-in: no probe may be sent")
	}
}

func TestProbeAnthropicProtocolAndDownProvider(t *testing.T) {
	pool, db, _ := newTestPool(t, Options{})
	m, ts := mockServer(t, mockupstream.Config{APIKeys: []string{"sk-ant"}})
	p := addProvider(t, db, "anthropic", ts.URL, "anthropic", true)
	addKey(t, db, p, "k", "sk-ant", 1, 0, 0, 0)
	pool.CheckProvider(context.Background(), nil, p)
	if r := m.Requests(); len(r) != 1 || r[0].Header.Get("x-api-key") != "sk-ant" || r[0].Path != "/v1/models" {
		t.Fatalf("%+v", r)
	}
	// unreachable vendor -> down + network class, key gets a cooldown
	dead := httptest.NewServer(http.NotFoundHandler())
	url := dead.URL
	dead.Close()
	p2 := addProvider(t, db, "dead", url+"/v1", "openai", true)
	k2 := addKey(t, db, p2, "k", "sk-dead", 1, 0, 0, 0)
	pool.CheckProvider(context.Background(), nil, p2)
	var prov data.Provider
	db.First(&prov, p2.ID)
	var row data.ProviderAPIKey
	db.First(&row, k2.ID)
	if prov.HealthStatus != 2 || prov.HealthError != "network" || row.LastErrorClass != "network" {
		t.Fatalf("%+v %+v", prov, row)
	}
}

func TestInconclusiveProbeDoesNotTouchHealth(t *testing.T) {
	pool, db, _ := newTestPool(t, Options{})
	ts := httptest.NewServer(http.NotFoundHandler()) // vendor without a /models endpoint
	t.Cleanup(ts.Close)
	p := addProvider(t, db, "p", ts.URL, "openai", true)
	k := addKey(t, db, p, "k", "sk-k", 1, 0, 0, 0)
	pool.CheckProvider(context.Background(), nil, p)
	var prov data.Provider
	var row data.ProviderAPIKey
	db.First(&prov, p.ID)
	db.First(&row, k.ID)
	if prov.HealthStatus != 0 || row.LastErrorClass != "" || row.CooldownUntil != nil || row.LastCheckedAt == nil {
		t.Fatalf("404 on /models proves nothing: %+v %+v", prov, row)
	}
}

func TestManualTestRevivesInvalidKeyAndKeepsRateLimitCooldown(t *testing.T) {
	pool, db, clk := newTestPool(t, Options{})
	_, ts := mockServer(t, mockupstream.Config{APIKeys: []string{"sk-ok"}})
	p := addProvider(t, db, "p", ts.URL+"/v1", "openai", false)
	k := addKey(t, db, p, "k", "sk-ok", 1, 0, 0, 0)
	db.Model(&data.ProviderAPIKey{}).Where("id = ?", k.ID).Update("status", "invalid")
	db.First(&k, k.ID)
	res := pool.TestKey(context.Background(), nil, p, &k)
	if !res.OK || res.KeyState != "ready" {
		t.Fatalf("%+v", res)
	}
	// a 429 cooldown must survive a passing /models probe (it proves nothing about chat limits)
	sel, _ := pool.Pick(p, nil)
	pool.ReportFailure(sel, Failure{Class: ClassRateLimited, RetryAfter: time.Hour})
	_ = clk
	db.First(&k, k.ID)
	res = pool.TestKey(context.Background(), nil, p, &k)
	if !res.OK || res.KeyState != "cooldown" {
		t.Fatalf("%+v", res)
	}
}

func TestEffectiveUsedAndStaleReset(t *testing.T) {
	pool, db, clk := newTestPool(t, Options{})
	p := addProvider(t, db, "p", "http://x", "openai", false)
	k := addKey(t, db, p, "k", "sk-k", 1, 0, 0, 0)
	sel, _ := pool.Pick(p, nil)
	pool.AddUsage(sel, 500)
	pool.AddUsage(sel, 250)
	db.First(&k, k.ID)
	if k.UsedQuotaToday != 750 || k.TotalRequests != 2 || k.TotalTokens != 750 || k.QuotaDay != "2026-05-01" {
		t.Fatalf("%+v", k)
	}
	clk.t = clk.t.Add(24 * time.Hour)
	if EffectiveUsed(k, pool.today()) != 0 {
		t.Fatal("yesterday's counter must read as zero today")
	}
	pool.ResetStaleQuotas()
	db.First(&k, k.ID)
	if k.UsedQuotaToday != 0 || k.TotalTokens != 750 {
		t.Fatalf("reset must only touch the daily counter: %+v", k)
	}
	pool.AddUsage(sel, 5)
	db.First(&k, k.ID)
	if k.UsedQuotaToday != 5 || k.TotalTokens != 755 {
		t.Fatalf("%+v", k)
	}
	// unstamped legacy rows are taken at face value, not wiped
	db.Model(&data.ProviderAPIKey{}).Where("id = ?", k.ID).UpdateColumns(map[string]interface{}{"used_quota_today": 42, "quota_day": ""})
	pool.ResetStaleQuotas()
	db.First(&k, k.ID)
	if k.UsedQuotaToday != 42 {
		t.Fatalf("legacy rows must not be wiped: %+v", k)
	}
}

func TestHealthLoopTicksAndStops(t *testing.T) {
	t.Setenv(EnvHealthInterval, "40ms")
	pool, db, _ := newTestPool(t, Options{})
	m, ts := mockServer(t, mockupstream.Config{})
	p := addProvider(t, db, "p", ts.URL+"/v1", "openai", true)
	addKey(t, db, p, "k", "sk-k", 1, 0, 0, 0)
	ctx, cancel := context.WithCancel(context.Background())
	if !StartHealthLoop(ctx, pool) {
		t.Fatal("loop should start")
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		var prov data.Provider
		db.First(&prov, p.ID)
		if prov.HealthStatus == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("loop never updated the provider health")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	time.Sleep(150 * time.Millisecond)
	n := len(m.Requests())
	time.Sleep(200 * time.Millisecond)
	if len(m.Requests()) != n {
		t.Fatal("loop kept probing after cancel")
	}
}
