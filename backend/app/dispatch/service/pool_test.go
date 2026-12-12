package service

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/keypool"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
)

// ---------- helpers ----------

// clock is a settable time source for the pool.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *clock { return &clock{t: time.Date(2026, 3, 10, 12, 0, 0, 0, time.Local)} }
func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}
func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// usePool installs a pool with a fake clock and a seeded random source for this env's DB.
func (e *env) usePool(pol keypool.Policy) (*keypool.Pool, *clock) {
	clk := newClock()
	rng := rand.New(rand.NewSource(7))
	var mu sync.Mutex
	p := keypool.New(e.db, keypool.Options{Policy: pol, Now: clk.Now, Rand: func() float64 {
		mu.Lock()
		defer mu.Unlock()
		return rng.Float64()
	}})
	keypool.Register(e.db, p)
	return p, clk
}

// keyedMock is a mock upstream whose failure mode depends on the credential it receives.
type keyedMock struct {
	*mockupstream.Server
	mu    sync.Mutex
	modes map[string]string
	URL   string
}

func (k *keyedMock) setMode(key, mode string) {
	k.mu.Lock()
	k.modes[key] = mode
	k.mu.Unlock()
}

func (k *keyedMock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("x-api-key")
	if key == "" {
		key = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	k.mu.Lock()
	m := k.modes[key]
	k.mu.Unlock()
	if m != "" {
		r.Header.Set("X-Mock-Mode", m)
	}
	k.Server.ServeHTTP(w, r)
}

// hits counts requests that carried the credential.
func (k *keyedMock) hits(key string) int {
	n := 0
	for _, r := range k.Requests() {
		if r.Method != "POST" {
			continue
		}
		if r.Header.Get("x-api-key") == key || r.Header.Get("Authorization") == "Bearer "+key {
			n++
		}
	}
	return n
}

func (e *env) keyedUpstream(cfg mockupstream.Config, allowed []string, modes map[string]string) *keyedMock {
	cfg.APIKeys = allowed
	km := &keyedMock{Server: mockupstream.New(cfg), modes: map[string]string{}}
	for k, v := range modes {
		km.modes[k] = v
	}
	ts := httptest.NewServer(km)
	e.t.Cleanup(ts.Close)
	km.URL = ts.URL
	return km
}

// poolKey inserts a sealed pool key.
func (e *env) poolKey(p data.Provider, name, secret string, weight, prio, rpm int, dailyQuota int64) data.ProviderAPIKey {
	e.t.Helper()
	sealed, err := data.SealUpstreamKey(secret)
	if err != nil {
		e.t.Fatal(err)
	}
	k := data.ProviderAPIKey{ProviderID: p.ID, KeyName: name, KeyPrefix: data.MaskUpstreamKey(secret), KeyCipher: sealed,
		Enabled: true, Weight: weight, Priority: prio, RateLimitPerMinute: rpm, DailyQuota: dailyQuota, Status: "active",
		CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := data.CreateProviderAPIKey(e.db, &k); err != nil {
		e.t.Fatal(err)
	}
	return k
}

// poolProvider registers a provider WITHOUT the legacy provider.APIKey (pool only).
func (e *env) poolProvider(code, url string, proto pproto) data.Provider {
	p := e.provider(code, url, proto)
	e.db.Model(&p).Update("api_key", "")
	p.APIKey = ""
	return p
}

func (e *env) reloadKey(id int64) data.ProviderAPIKey {
	var k data.ProviderAPIKey
	if err := e.db.First(&k, id).Error; err != nil {
		e.t.Fatal(err)
	}
	return k
}

func (e *env) chat(model, prompt string, stream bool) (int, string) {
	resp := e.do("/v1/chat/completions", buildReq(protoChat, model, "", prompt, stream, false), nil)
	body := readBody(e.t, resp)
	return resp.StatusCode, body
}

func (e *env) lastLog() data.RequestLog {
	e.t.Helper()
	var l data.RequestLog
	deadline := time.Now().Add(3 * time.Second)
	for {
		if e.db.Order("id desc").First(&l).Error == nil {
			time.Sleep(20 * time.Millisecond)
			e.db.Order("id desc").First(&l)
			return l
		}
		if time.Now().After(deadline) {
			e.t.Fatal("no request log")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func mustNotContain(t *testing.T, what, s string, secrets ...string) {
	t.Helper()
	for _, sec := range secrets {
		if sec != "" && strings.Contains(s, sec) {
			t.Fatalf("%s leaks upstream key %q:\n%s", what, sec, s)
		}
	}
}

// ---------- tests ----------

func TestPoolWeightedDistributionAndPriorityTiers(t *testing.T) {
	e := newEnv(t)
	e.usePool(keypool.Policy{})
	m := e.keyedUpstream(mockupstream.Config{}, []string{"sk-a", "sk-b", "sk-c", "sk-low"}, nil)
	p := e.poolProvider("pw", m.URL, protoChat)
	e.model("m-w", "pw")
	e.poolKey(p, "a", "sk-a", 1, 0, 0, 0)
	e.poolKey(p, "b", "sk-b", 3, 0, 0, 0)
	e.poolKey(p, "c", "sk-c", 0, 0, 0, 0) // weight 0 in the same tier is never picked while others have weight
	e.poolKey(p, "low", "sk-low", 100, 1, 0, 0)

	const n = 200
	for i := 0; i < n; i++ {
		if code, body := e.chat("m-w", "hi", false); code != 200 {
			t.Fatalf("req %d: %d %s", i, code, body)
		}
	}
	a, b, c, low := m.hits("sk-a"), m.hits("sk-b"), m.hits("sk-c"), m.hits("sk-low")
	if c != 0 || low != 0 {
		t.Fatalf("weight-0 key / lower priority tier must stay idle while tier 0 is healthy: c=%d low=%d", c, low)
	}
	if a+b != n {
		t.Fatalf("hits %d+%d != %d", a, b, n)
	}
	// expectation 25% / 75%; the random source is seeded, tolerance guards against drift
	if share := float64(b) / n; share < 0.65 || share > 0.85 {
		t.Fatalf("weight 1:3 produced b share %.2f (a=%d b=%d)", share, a, b)
	}
	// usage is accounted to the key that served the request, not "the first enabled key"
	ka, kb := e.reloadKey(1), e.reloadKey(2)
	if int(ka.TotalRequests) != a || int(kb.TotalRequests) != b {
		t.Fatalf("total_requests a=%d/%d b=%d/%d", ka.TotalRequests, a, kb.TotalRequests, b)
	}
	if ka.TotalTokens == 0 || ka.UsedQuotaToday != ka.TotalTokens {
		t.Fatalf("tokens not counted: %+v", ka)
	}
}

func TestSameProviderKeyFailoverBeforeFirstByte(t *testing.T) {
	for _, tc := range []struct {
		name, mode, class string
	}{{"429", mockupstream.Mode429, "rate_limited"}, {"500", mockupstream.Mode500, "server_error"}} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%v", tc.name, stream), func(t *testing.T) {
				e := newEnv(t)
				pool, clk := e.usePool(keypool.Policy{})
				m := e.keyedUpstream(mockupstream.Config{RetryAfter: "30"}, []string{"sk-bad", "sk-good"}, map[string]string{"sk-bad": tc.mode})
				other, tsOther := e.upstream(mockupstream.Config{})
				p := e.poolProvider("pa", m.URL, protoChat)
				e.provider("pz", tsOther.URL, protoChat)
				bad := e.poolKey(p, "bad", "sk-bad", 1, 0, 0, 0)
				good := e.poolKey(p, "good", "sk-good", 1, 1, 0, 0)
				e.model("m-kf", "pa")
				e.failover("pa", "pz")

				code, body := e.chat("m-kf", "failover", stream)
				if code != 200 {
					t.Fatalf("%d %s", code, body)
				}
				if m.hits("sk-bad") != 1 || m.hits("sk-good") != 1 {
					t.Fatalf("want bad=1 good=1, got bad=%d good=%d", m.hits("sk-bad"), m.hits("sk-good"))
				}
				if len(other.Requests()) != 0 {
					t.Fatal("next KEY of the same provider must be tried before the next provider")
				}
				l := e.lastLog()
				if l.ProviderKeyID != good.ID || l.ProviderCode != "pa" || !l.Success {
					t.Fatalf("log must record the serving key: %+v", l)
				}
				if !strings.Contains(l.ErrorMessage, fmt.Sprintf("key #%d status=", bad.ID)) {
					t.Fatalf("failover trail missing: %q", l.ErrorMessage)
				}
				kb := e.reloadKey(bad.ID)
				if kb.CooldownUntil == nil || kb.LastErrorClass != tc.class || kb.ConsecutiveFailures != 1 {
					t.Fatalf("bad key state not persisted: %+v", kb)
				}
				if st := pool.Inspect(kb); st.State != "cooldown" {
					t.Fatalf("state=%s", st.State)
				}
				// cooldown skip: the bad key is not even contacted while cooling
				before := m.hits("sk-bad")
				if code, body := e.chat("m-kf", "again", stream); code != 200 {
					t.Fatalf("%d %s", code, body)
				}
				if m.hits("sk-bad") != before {
					t.Fatal("cooling key was contacted")
				}
				// recovery after the cooldown (honours Retry-After: 30 for 429; 5s for 5xx)
				clk.Advance(61 * time.Second)
				m.setMode("sk-bad", "")
				for i := 0; i < 20 && m.hits("sk-bad") == before; i++ { // priority 0 comes first again
					if code, body := e.chat("m-kf", "recovered", stream); code != 200 {
						t.Fatalf("%d %s", code, body)
					}
				}
				if m.hits("sk-bad") == before {
					t.Fatal("key never came back after the cooldown")
				}
				kb = e.reloadKey(bad.ID)
				if kb.CooldownUntil != nil || kb.ConsecutiveFailures != 0 {
					t.Fatalf("success must reset the failure state: %+v", kb)
				}
				mustNotContain(t, "client body", body, "sk-bad", "sk-good", upKey)
			})
		}
	}
}

func TestRetryAfterIsHonoured(t *testing.T) {
	e := newEnv(t)
	_, clk := e.usePool(keypool.Policy{})
	m := e.keyedUpstream(mockupstream.Config{RetryAfter: "120"}, []string{"sk-1"}, map[string]string{"sk-1": mockupstream.Mode429})
	p := e.poolProvider("pr", m.URL, protoChat)
	k := e.poolKey(p, "only", "sk-1", 1, 0, 0, 0)
	e.model("m-ra", "pr")

	resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-ra", "", "x", false, false), nil)
	body := readBody(t, resp)
	if resp.StatusCode != 429 || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("exhausted 429 must carry Retry-After: %d %v %s", resp.StatusCode, resp.Header, body)
	}
	row := e.reloadKey(k.ID)
	if row.CooldownUntil == nil || row.CooldownUntil.Sub(clk.Now()) < 119*time.Second || row.CooldownUntil.Sub(clk.Now()) > 121*time.Second {
		t.Fatalf("cooldown should follow Retry-After=120: %v", row.CooldownUntil)
	}
	// second request is refused locally, upstream not contacted
	n := m.hits("sk-1")
	resp = e.do("/v1/chat/completions", buildReq(protoChat, "m-ra", "", "x", false, false), nil)
	body = readBody(t, resp)
	if m.hits("sk-1") != n {
		t.Fatal("cooling key contacted")
	}
	if resp.StatusCode != 503 || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("want 503+Retry-After while every key is cooling, got %d %v %s", resp.StatusCode, resp.Header, body)
	}
	mustNotContain(t, "client body", body, "sk-1")
}

func TestExponentialBackoffWithoutRetryAfter(t *testing.T) {
	e := newEnv(t)
	_, clk := e.usePool(keypool.Policy{RateLimitBase: 30 * time.Second})
	m := e.keyedUpstream(mockupstream.Config{}, []string{"sk-1"}, map[string]string{"sk-1": mockupstream.Mode500})
	p := e.poolProvider("pe", m.URL, protoChat)
	k := e.poolKey(p, "only", "sk-1", 1, 0, 0, 0)
	e.model("m-eb", "pe")
	var prev time.Duration
	for i := 0; i < 3; i++ {
		e.chat("m-eb", "x", false)
		row := e.reloadKey(k.ID)
		d := row.CooldownUntil.Sub(clk.Now())
		if i > 0 && d <= prev {
			t.Fatalf("cooldown must escalate: %v then %v", prev, d)
		}
		prev = d
		clk.Advance(d + time.Second)
	}
}

func TestInvalidKeyDemotion(t *testing.T) {
	e := newEnv(t)
	_, clk := e.usePool(keypool.Policy{})
	// sk-revoked is not in the allow list -> the mock answers 401 for it
	m := e.keyedUpstream(mockupstream.Config{}, []string{"sk-good"}, nil)
	p := e.poolProvider("pi", m.URL, protoChat)
	revoked := e.poolKey(p, "revoked", "sk-revoked", 1, 0, 0, 0)
	e.poolKey(p, "good", "sk-good", 1, 1, 0, 0)
	e.model("m-inv", "pi")

	for i := 0; i < 3; i++ {
		code, body := e.chat("m-inv", "x", false)
		if code != 200 {
			t.Fatalf("round %d: failover to the good key expected: %d %s", i, code, body)
		}
		mustNotContain(t, "client body", body, "sk-revoked", "sk-good")
		clk.Advance(2 * time.Hour) // outlast the auth cooldown so the key is retried
	}
	row := e.reloadKey(revoked.ID)
	if row.Status != "invalid" || row.LastErrorClass != "auth" {
		t.Fatalf("3 consecutive 401s must mark the key invalid: %+v", row)
	}
	n := m.hits("sk-revoked")
	for i := 0; i < 5; i++ {
		if code, _ := e.chat("m-inv", "x", false); code != 200 {
			t.Fatal("good key must keep serving")
		}
	}
	if m.hits("sk-revoked") != n {
		t.Fatal("invalid key must never be contacted again")
	}
	if st := keypool.For(e.db).Inspect(row); st.State != "invalid" {
		t.Fatalf("state=%s", st.State)
	}
}

func TestAllKeysUnauthorizedHidesDetails(t *testing.T) {
	e := newEnv(t)
	e.usePool(keypool.Policy{})
	m := e.keyedUpstream(mockupstream.Config{}, []string{"sk-nobody"}, nil)
	p := e.poolProvider("pu", m.URL, protoChat)
	e.poolKey(p, "k1", "sk-secret-one", 1, 0, 0, 0)
	e.poolKey(p, "k2", "sk-secret-two", 1, 0, 0, 0)
	e.model("m-un", "pu")
	for _, stream := range []bool{false, true} {
		for _, client := range allProtos {
			resp := e.do(clientPath(client), buildReq(client, "m-un", "", "x", stream, false), clientHeaders(client))
			body := readBody(t, resp)
			// first request: 502 (auth failed everywhere); afterwards both keys are cooling -> 503
			if resp.StatusCode != 502 && resp.StatusCode != 503 {
				t.Fatalf("%s/%v: want 502/503 got %d %s", client, stream, resp.StatusCode, body)
			}
			mustNotContain(t, "client error body", body, "sk-secret-one", "sk-secret-two")
		}
	}
	var logs []data.RequestLog
	e.db.Find(&logs)
	for _, l := range logs {
		mustNotContain(t, "request log", l.ErrorMessage, "sk-secret-one", "sk-secret-two")
	}
}

func TestDailyQuotaCutoffAndDayReset(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprintf("stream=%v", stream), func(t *testing.T) {
			e := newEnv(t)
			_, clk := e.usePool(keypool.Policy{})
			m := e.keyedUpstream(mockupstream.Config{Usage: &mockupstream.Usage{In: 60, Out: 60}}, []string{"sk-q", "sk-open"}, nil)
			p := e.poolProvider("pq", m.URL, protoChat)
			q := e.poolKey(p, "quota", "sk-q", 1, 0, 0, 100) // 100 tokens/day; one request = 120
			e.poolKey(p, "open", "sk-open", 1, 1, 0, 0)
			e.model("m-q", "pq")

			if code, body := e.chat("m-q", "one", stream); code != 200 {
				t.Fatalf("%d %s", code, body)
			}
			row := e.reloadKey(q.ID)
			if row.UsedQuotaToday != 120 || row.TotalTokens != 120 || row.TotalRequests != 1 {
				t.Fatalf("usage not accounted (stream=%v): %+v", stream, row)
			}
			if st := keypool.For(e.db).Inspect(row); st.State != "quota_exhausted" {
				t.Fatalf("state=%s", st.State)
			}
			// over quota: the open key serves, the quota key is not contacted
			for i := 0; i < 3; i++ {
				if code, _ := e.chat("m-q", "two", stream); code != 200 {
					t.Fatal("open key must serve")
				}
			}
			if m.hits("sk-q") != 1 {
				t.Fatalf("quota key contacted after exhaustion: %d", m.hits("sk-q"))
			}
			// next day: counter resets and the key is eligible again
			clk.Advance(25 * time.Hour)
			if code, _ := e.chat("m-q", "three", stream); code != 200 {
				t.Fatal("request after day change failed")
			}
			if m.hits("sk-q") != 2 {
				t.Fatalf("quota key should be back after the day change: %d", m.hits("sk-q"))
			}
			row = e.reloadKey(q.ID)
			if row.UsedQuotaToday != 120 || row.QuotaDay != clk.Now().Format("2006-01-02") {
				t.Fatalf("daily counter must restart from the new request: %+v", row)
			}
		})
	}
}

func TestQuotaExhaustedEverywhereReturns429(t *testing.T) {
	e := newEnv(t)
	e.usePool(keypool.Policy{})
	m := e.keyedUpstream(mockupstream.Config{Usage: &mockupstream.Usage{In: 60, Out: 60}}, []string{"sk-q"}, nil)
	p := e.poolProvider("pq2", m.URL, protoChat)
	e.poolKey(p, "quota", "sk-q", 1, 0, 0, 50)
	e.model("m-q2", "pq2")
	if code, _ := e.chat("m-q2", "one", false); code != 200 {
		t.Fatal("first request must pass")
	}
	resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-q2", "", "x", false, false), nil)
	body := readBody(t, resp)
	if resp.StatusCode != 429 || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("%d %v %s", resp.StatusCode, resp.Header, body)
	}
	mustNotContain(t, "client body", body, "sk-q")
}

func TestPerKeyRateLimitSkip(t *testing.T) {
	e := newEnv(t)
	_, clk := e.usePool(keypool.Policy{})
	m := e.keyedUpstream(mockupstream.Config{}, []string{"sk-r1", "sk-r2"}, nil)
	p := e.poolProvider("pl", m.URL, protoChat)
	e.poolKey(p, "r1", "sk-r1", 1, 0, 2, 0) // 2 requests / minute
	e.poolKey(p, "r2", "sk-r2", 1, 1, 0, 0)
	e.model("m-rl", "pl")
	for i := 0; i < 5; i++ {
		if code, body := e.chat("m-rl", "x", false); code != 200 {
			t.Fatalf("%d %s", code, body)
		}
	}
	if m.hits("sk-r1") != 2 || m.hits("sk-r2") != 3 {
		t.Fatalf("rpm=2 key must take exactly 2 of 5 requests inside the window: r1=%d r2=%d", m.hits("sk-r1"), m.hits("sk-r2"))
	}
	clk.Advance(61 * time.Second) // window slides
	if code, _ := e.chat("m-rl", "x", false); code != 200 {
		t.Fatal("request failed")
	}
	if m.hits("sk-r1") != 3 {
		t.Fatalf("r1 must be eligible again after the window: %d", m.hits("sk-r1"))
	}
}

func TestOnlyKeyOverRateLimitReturns429(t *testing.T) {
	e := newEnv(t)
	e.usePool(keypool.Policy{})
	m := e.keyedUpstream(mockupstream.Config{}, []string{"sk-r"}, nil)
	p := e.poolProvider("pl2", m.URL, protoChat)
	e.poolKey(p, "r", "sk-r", 1, 0, 1, 0)
	e.model("m-rl2", "pl2")
	if code, _ := e.chat("m-rl2", "x", false); code != 200 {
		t.Fatal("first request")
	}
	resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-rl2", "", "x", false, false), nil)
	body := readBody(t, resp)
	if resp.StatusCode != 429 || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("%d %v %s", resp.StatusCode, resp.Header, body)
	}
	if m.hits("sk-r") != 1 {
		t.Fatal("over-limit key contacted")
	}
}

func TestProviderCircuitBreaker(t *testing.T) {
	e := newEnv(t)
	_, clk := e.usePool(keypool.Policy{BreakerThreshold: 3, ServerBase: time.Millisecond})
	bad := e.keyedUpstream(mockupstream.Config{DefaultMode: mockupstream.Mode500}, nil, nil)
	good, tsGood := e.upstream(mockupstream.Config{})
	pa := e.poolProvider("pbk", bad.URL, protoChat)
	e.poolKey(pa, "k1", "sk-1", 1, 0, 0, 0)
	e.poolKey(pa, "k2", "sk-2", 1, 0, 0, 0)
	e.provider("pgood", tsGood.URL, protoChat)
	e.model("m-cb", "pbk")
	e.failover("pbk", "pgood")

	for i := 0; i < 4; i++ {
		clk.Advance(time.Second) // outlast the (tiny) per-key cooldown, not the breaker
		if code, body := e.chat("m-cb", "x", false); code != 200 {
			t.Fatalf("round %d: %d %s", i, code, body)
		}
	}
	var prov data.Provider
	e.db.First(&prov, pa.ID)
	if prov.HealthStatus != 2 {
		t.Fatalf("breaker must flag the provider down: %+v", prov)
	}
	n := len(bad.Requests())
	clk.Advance(time.Second)
	if code, _ := e.chat("m-cb", "x", false); code != 200 {
		t.Fatal("fallback provider must serve")
	}
	if len(bad.Requests()) != n {
		t.Fatal("open circuit must skip the provider entirely")
	}
	if len(good.Requests()) < 5 {
		t.Fatalf("fallback hits=%d", len(good.Requests()))
	}
	// half-open after the cooldown: a healthy upstream closes it again
	clk.Advance(5 * time.Minute)
	bad.Server.Reset()
	if _, open := keypool.For(e.db).ProviderCooldown(pa.ID); open {
		t.Fatal("breaker should have expired")
	}
}

func TestLegacyProviderKeyFallbackAndDisabledPool(t *testing.T) {
	e := newEnv(t)
	e.usePool(keypool.Policy{})
	m, ts := e.upstream(mockupstream.Config{})
	p := e.provider("pleg", ts.URL, protoChat) // provider.APIKey = upKey, no pool rows
	e.model("m-leg", "pleg")
	if code, body := e.chat("m-leg", "legacy", false); code != 200 {
		t.Fatalf("legacy fallback broken: %d %s", code, body)
	}
	if len(m.Requests()) != 1 {
		t.Fatal("legacy key not used")
	}
	// a pool exists but every key is disabled: the legacy key must NOT silently take over
	k := e.poolKey(p, "off", "sk-off", 1, 0, 0, 0)
	e.db.Model(&data.ProviderAPIKey{}).Where("id = ?", k.ID).Update("enabled", false)
	code, _ := e.chat("m-leg", "legacy", false)
	if code == 200 || len(m.Requests()) != 1 {
		t.Fatalf("disabled pool must not fall back to the legacy key (status %d)", code)
	}
}

func TestStreamTokensCountedOnServingKey(t *testing.T) {
	e := newEnv(t)
	e.usePool(keypool.Policy{})
	m := e.keyedUpstream(mockupstream.Config{Usage: &mockupstream.Usage{In: 10, Out: 20}}, []string{"sk-s"}, nil)
	p := e.poolProvider("ps", m.URL, protoChat)
	k := e.poolKey(p, "s", "sk-s", 1, 0, 0, 0)
	e.model("m-s", "ps")
	for _, client := range allProtos {
		resp := e.do(clientPath(client), buildReq(client, "m-s", "", "x", true, false), clientHeaders(client))
		readBody(t, resp)
		e.waitLogs(1)
	}
	row := e.reloadKey(k.ID)
	if row.TotalRequests != 3 || row.TotalTokens != 90 {
		t.Fatalf("stream usage: %+v", row)
	}
}

func TestKeyTrailIsNotStoredAsSecret(t *testing.T) {
	// the request log carries only the numeric key id
	e := newEnv(t)
	e.usePool(keypool.Policy{})
	m := e.keyedUpstream(mockupstream.Config{}, []string{"sk-log"}, nil)
	p := e.poolProvider("plg", m.URL, protoChat)
	k := e.poolKey(p, "log", "sk-log", 1, 0, 0, 0)
	e.model("m-lg", "plg")
	e.chat("m-lg", "x", false)
	l := e.lastLog()
	if l.ProviderKeyID != k.ID {
		t.Fatalf("log key id %d want %d", l.ProviderKeyID, k.ID)
	}
	b, _ := json.Marshal(l)
	mustNotContain(t, "request log row", string(b), "sk-log")
}
