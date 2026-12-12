package keypool

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/redisx"
	"github.com/ai-dashboad/ai-panel/backend/pkg/redisx/redistest"
	"gorm.io/gorm"
)

func newRedisStore(t *testing.T, srv *redistest.Server) *RedisStore {
	t.Helper()
	c, err := redisx.New(redisx.Config{URL: srv.URL(), Prefix: "t:", Timeout: 500 * time.Millisecond, ProbeInterval: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return NewRedisStore(c, nil)
}

func TestRedisStoreStateRoundTripAndSeed(t *testing.T) {
	srv := redistest.Start(t)
	s := newRedisStore(t, srv)
	if _, ok := s.Load("key:1"); ok {
		t.Fatal("unknown scope must not exist")
	}
	until := time.Now().Add(time.Minute).Truncate(time.Millisecond)
	s.Seed("key:1", State{Failures: 2, CooldownUntil: until, LastClass: ClassRateLimited})
	s.Seed("key:1", State{Failures: 99}) // second seed must not overwrite
	st, ok := s.Load("key:1")
	if !ok || st.Failures != 2 || !st.CooldownUntil.Equal(until) || st.LastClass != ClassRateLimited || !st.LastErrAt.IsZero() {
		t.Fatalf("seed: %+v ok=%v", st, ok)
	}
	for i := 0; i < RecentWindow+20; i++ {
		ok := i%2 == 0
		s.Apply("key:2", func(st *State) { st.Recent = append(st.Recent, ok) })
	}
	st, _ = s.Load("key:2")
	if len(st.Recent) != RecentWindow {
		t.Fatalf("ring size %d", len(st.Recent))
	}
	if r, n, ok := st.SuccessRate(); !ok || n != RecentWindow || r < 0.45 || r > 0.55 {
		t.Fatalf("rate=%v n=%d", r, n)
	}
	out := s.Apply("key:2", func(st *State) { st.Failures = 7; st.AuthFailures = 3; st.LastErrAt = until })
	if out.Failures != 7 || out.AuthFailures != 3 || !out.LastErrAt.Equal(until) || len(out.Recent) != RecentWindow {
		t.Fatalf("apply result %+v", out)
	}
}

func TestRedisStoreSlidingWindowSharedAcrossNodes(t *testing.T) {
	srv := redistest.Start(t)
	a, b := newRedisStore(t, srv), newRedisStore(t, srv)
	now := time.Now()
	for i := 0; i < 3; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		if ok, _ := s.Acquire("k", 3, now.Add(time.Duration(i)*time.Second), time.Minute); !ok {
			t.Fatalf("acquire %d refused", i)
		}
	}
	ok, retry := b.Acquire("k", 3, now.Add(10*time.Second), time.Minute)
	if ok || retry < 49*time.Second || retry > 51*time.Second {
		t.Fatalf("4th must be refused with ~50s wait, got ok=%v retry=%v", ok, retry)
	}
	cnt, frees := a.WindowCount("k", now.Add(10*time.Second), time.Minute)
	if cnt != 3 || frees.Sub(now.Add(10*time.Second)) < 49*time.Second || frees.Sub(now.Add(10*time.Second)) > 51*time.Second {
		t.Fatalf("window count %d frees %v", cnt, frees)
	}
	if ok, _ := a.Acquire("k", 3, now.Add(61*time.Second), time.Minute); !ok {
		t.Fatal("window must slide")
	}
	if ok, _ := a.Acquire("unlimited", 0, now, time.Minute); !ok {
		t.Fatal("limit 0 = unlimited")
	}
	if c, _ := a.WindowCount("never-seen", now, time.Minute); c != 0 {
		t.Fatal("unknown scope has an empty window")
	}
}

// Many nodes and goroutines hammer one scope's window: never more than the limit, and none lost.
func TestRedisStoreAcquireIsAtomicAcrossNodes(t *testing.T) {
	srv := redistest.Start(t)
	stores := []*RedisStore{newRedisStore(t, srv), newRedisStore(t, srv), newRedisStore(t, srv)}
	now := time.Now()
	var granted atomic.Int64
	var wg sync.WaitGroup
	for g := 0; g < 30; g++ {
		wg.Add(1)
		go func(s *RedisStore) {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				if ok, _ := s.Acquire("hot", 50, now, time.Minute); ok {
					granted.Add(1)
				}
			}
		}(stores[g%3])
	}
	wg.Wait()
	if granted.Load() != 50 {
		t.Fatalf("granted %d, want exactly 50", granted.Load())
	}
}

// Apply must not lose updates when several nodes mutate the same scope at once.
func TestRedisStoreApplyIsAtomicAcrossNodes(t *testing.T) {
	srv := redistest.Start(t)
	stores := []*RedisStore{newRedisStore(t, srv), newRedisStore(t, srv), newRedisStore(t, srv)}
	const workers, each = 30, 10
	var wg sync.WaitGroup
	for g := 0; g < workers; g++ {
		wg.Add(1)
		go func(s *RedisStore) {
			defer wg.Done()
			for i := 0; i < each; i++ {
				s.Apply("key:hot", func(st *State) { st.Failures++ })
			}
		}(stores[g%3])
	}
	wg.Wait()
	st, ok := stores[0].Load("key:hot")
	if !ok || st.Failures != workers*each {
		t.Fatalf("lost updates: Failures=%d, want %d", st.Failures, workers*each)
	}
}

// ---------------------------------------------------------------- Pool on top of two nodes

// twoNodePools builds two Pools that each have their own database and their own RedisStore, so the
// only thing they share is the Redis server (rows are identical, so provider/key ids match).
func twoNodePools(t *testing.T, srv *redistest.Server, rpm int) (a, b *Pool, p data.Provider, keys []data.ProviderAPIKey, clk *fakeClock) {
	t.Helper()
	clk = &fakeClock{t: time.Date(2026, 5, 1, 10, 0, 0, 0, time.Local)}
	mk := func() (*Pool, *gorm.DB) {
		db := testDB(t)
		pool := New(db, Options{Store: newRedisStore(t, srv), Now: clk.now, Rand: func() float64 { return 0 }})
		return pool, db
	}
	a, dbA := mk()
	b, dbB := mk()
	for _, db := range []*gorm.DB{dbA, dbB} {
		p = addProvider(t, db, "p", "http://x", "openai", false)
	}
	keys = nil
	for _, name := range []string{"k1", "k2"} {
		addKey(t, dbB, p, name, "sk-"+name, 1, 0, rpm, 0)
		keys = append(keys, addKey(t, dbA, p, name, "sk-"+name, 1, 0, rpm, 0))
	}
	return a, b, p, keys, clk
}

// (e) A cooldown opened by one node is honoured by the other: its Pick skips that key.
func TestRedisPoolCooldownSharedAcrossNodes(t *testing.T) {
	srv := redistest.Start(t)
	a, b, p, keys, clk := twoNodePools(t, srv, 0)

	sel, _ := a.Pick(p, nil)
	if sel == nil || sel.KeyID != keys[0].ID {
		t.Fatalf("with a deterministic rand and equal weights, node a starts with key 1: %+v", sel)
	}
	if cool := a.ReportFailure(sel, Failure{Class: ClassRateLimited, Status: 429, RetryAfter: 45 * time.Second}); cool != 45*time.Second {
		t.Fatalf("cool=%v", cool)
	}
	for i := 0; i < 5; i++ {
		s2, sk := b.Pick(p, nil)
		if s2 == nil || s2.KeyID != keys[1].ID {
			t.Fatalf("node b must skip the key node a put on cooldown: %+v %+v", s2, sk)
		}
	}
	// node b's Inspect shows the same cooldown
	row := keys[0]
	if ks := b.Inspect(row); ks.State != "cooldown" || ks.CooldownUntil == nil {
		t.Fatalf("inspect on node b: %+v", ks)
	}
	// the second key fails on node b too: node a now has nothing to pick, and is told how long to wait
	s2, _ := b.Pick(p, nil)
	b.ReportFailure(s2, Failure{Class: ClassRateLimited, Status: 429, RetryAfter: 20 * time.Second})
	if s3, sk := a.Pick(p, nil); s3 != nil || sk.Reason != SkipCooldown || sk.Wait < 19*time.Second || sk.Wait > 21*time.Second {
		t.Fatalf("both keys cooling: %+v %+v", s3, sk)
	}
	// cooldown expires for everybody
	clk.t = clk.t.Add(21 * time.Second)
	if s3, _ := a.Pick(p, nil); s3 == nil || s3.KeyID != keys[1].ID {
		t.Fatalf("key 2 should be back after 21s: %+v", s3)
	}
	// success on one node clears the state for the other
	s4, _ := b.Pick(p, nil)
	b.ReportSuccess(s4)
	if ks := a.Inspect(keys[1]); ks.State != "ready" {
		t.Fatalf("after a success on node b: %+v", ks)
	}
}

// The provider circuit breaker is global as well.
func TestRedisPoolProviderBreakerSharedAcrossNodes(t *testing.T) {
	srv := redistest.Start(t)
	a, b, p, _, clk := twoNodePools(t, srv, 0)
	for i := 0; i < 5; i++ { // BreakerThreshold default 5, alternating nodes
		clk.t = clk.t.Add(time.Minute) // let the per-key cooldown of the previous failure expire
		n := a
		if i%2 == 1 {
			n = b
		}
		sel, _ := n.Pick(p, nil)
		if sel == nil {
			t.Fatalf("pick %d returned nothing", i)
		}
		n.ReportFailure(sel, Failure{Class: ClassServer, Status: 502})
	}
	if _, open := a.ProviderCooldown(p.ID); !open {
		t.Fatal("node a does not see the open circuit")
	}
	if sel, sk := b.Pick(p, nil); sel != nil || sk.Reason != SkipProviderCooldown {
		t.Fatalf("node b must refuse while the circuit is open: %+v %+v", sel, sk)
	}
}

// Per-key RPM is global: two nodes together cannot exceed the key's rate_limit_per_minute.
func TestRedisPoolKeyRPMIsGlobal(t *testing.T) {
	srv := redistest.Start(t)
	a, b, p, _, _ := twoNodePools(t, srv, 3) // two keys x 3 rpm
	picked := 0
	for i := 0; i < 20; i++ {
		n := a
		if i%2 == 1 {
			n = b
		}
		if sel, _ := n.Pick(p, nil); sel != nil {
			picked++
		}
	}
	if picked != 6 {
		t.Fatalf("picked %d, want 6 (2 keys x 3 rpm across both nodes)", picked)
	}
	if _, sk := a.Pick(p, nil); sk.Reason != SkipRateLimit || sk.Wait <= 0 {
		t.Fatalf("%+v", sk)
	}
}

// (f) Redis outage: Pick keeps working from node-local state; after recovery the shared state is used again.
func TestRedisStoreOutageFallsBackAndRecovers(t *testing.T) {
	srv := redistest.Start(t)
	a, b, p, keys, clk := twoNodePools(t, srv, 0)
	storeA := a.store.(*RedisStore)
	storeA.c.StartMonitor()
	b.store.(*RedisStore).c.StartMonitor()

	sel, _ := a.Pick(p, nil)
	a.ReportFailure(sel, Failure{Class: ClassRateLimited, Status: 429, RetryAfter: time.Minute})

	srv.Stop()
	start := time.Now()
	s2, sk := a.Pick(p, nil)
	if s2 == nil {
		t.Fatalf("Pick must keep working while Redis is down: %+v", sk)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("Pick took %v with Redis down", time.Since(start))
	}
	if !storeA.Degraded() {
		t.Fatal("store should report degraded")
	}
	// local state still works: a failure recorded now is honoured by this node
	a.ReportFailure(s2, Failure{Class: ClassRateLimited, Status: 429, RetryAfter: time.Minute})
	if s3, sk := a.Pick(p, nil); s3 != nil {
		t.Fatalf("local fallback must remember the cooldown it just recorded: %+v %+v", s3, sk)
	}

	srv.Restart() // a fresh, empty Redis
	deadline := time.Now().Add(8 * time.Second)
	for storeA.Degraded() {
		if time.Now().After(deadline) {
			t.Fatal("store did not leave degraded mode")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// (the cooldowns from before the outage were mirrored to node a's DB and are re-seeded; let them lapse)
	clk.t = clk.t.Add(2 * time.Minute)
	// shared again: a failure on node a is visible on node b
	sel, _ = a.Pick(p, nil)
	if sel == nil {
		t.Fatal("pick after recovery failed")
	}
	a.ReportFailure(sel, Failure{Class: ClassRateLimited, Status: 429, RetryAfter: time.Minute})
	waitKeyCooling(t, b, keys, sel.KeyID)
}

func waitKeyCooling(t *testing.T, p *Pool, keys []data.ProviderAPIKey, id int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		for _, k := range keys {
			if k.ID == id {
				if ks := p.Inspect(k); ks.State == "cooldown" {
					return
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("key %d never showed as cooling on the other node", id)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
