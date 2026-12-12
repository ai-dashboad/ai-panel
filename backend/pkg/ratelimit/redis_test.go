package ratelimit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/redisx"
	"github.com/ai-dashboad/ai-panel/backend/pkg/redisx/redistest"
)

// node builds one independent gateway node: its own Redis connection pool, circuit breaker,
// fallback Memory and heartbeat, all pointing at the same server.
func node(t *testing.T, srv *redistest.Server, mut func(*redisx.Config, *RedisOptions)) *Redis {
	t.Helper()
	cfg := redisx.Config{URL: srv.URL(), Prefix: "t:", Timeout: 500 * time.Millisecond, ProbeInterval: 100 * time.Millisecond}
	opt := RedisOptions{}
	if mut != nil {
		mut(&cfg, &opt)
	}
	c, err := redisx.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	opt.Client = c
	r := NewRedis(opt)
	t.Cleanup(func() { r.Close(); _ = c.Close() })
	return r
}

func withClock(clk *fakeClock) func(*redisx.Config, *RedisOptions) {
	return func(_ *redisx.Config, o *RedisOptions) { o.Now = clk.Now }
}

// ---------------------------------------------------------------- parity with Memory (same scenarios as memory_test.go)

func TestRedisRPMSlidingWindow(t *testing.T) {
	srv := redistest.Start(t)
	clk := newClock()
	m := node(t, srv, withClock(clk))
	s := subj("key:a", Limits{RPM: 3})
	for i := 0; i < 3; i++ {
		l, d := m.Acquire(bg, s, 0)
		if d != nil {
			t.Fatalf("req %d denied: %+v", i, d)
		}
		l.Release()
		clk.Advance(time.Second)
	}
	_, d := m.Acquire(bg, s, 0)
	if d == nil || d.Reason != ReasonRPM {
		t.Fatalf("want rpm denial, got %+v", d)
	}
	if d.RetryAfter != 57*time.Second {
		t.Fatalf("retry-after = %v, want 57s", d.RetryAfter)
	}
	if d.Limit != 3 || d.Used != 3 || d.Needed != 1 || d.SubjectID != "key:a" {
		t.Fatalf("denial fields %+v", d)
	}
	if d.Info.LimitRequests != 3 || d.Info.RemainingRequests != 0 {
		t.Fatalf("info %+v", d.Info)
	}
	clk.Advance(57 * time.Second)
	l, d := m.Acquire(bg, s, 0)
	if d != nil {
		t.Fatalf("should be admitted after the retry-after: %+v", d)
	}
	l.Release()
	if u := m.Usage("key:a"); u.RPMUsed != 3 {
		t.Fatalf("usage %+v", u)
	}
}

func TestRedisTPMEstimateAndReconcile(t *testing.T) {
	srv := redistest.Start(t)
	clk := newClock()
	m := node(t, srv, withClock(clk))
	s := subj("key:a", Limits{TPM: 1000})
	l1, d := m.Acquire(bg, s, 800)
	if d != nil {
		t.Fatal(d)
	}
	if _, d = m.Acquire(bg, s, 300); d == nil || d.Reason != ReasonTPM || d.Permanent {
		t.Fatalf("want transient tpm denial, got %+v", d)
	}
	l1.Reconcile(100)
	l1.Reconcile(900) // ignored
	if u := m.Usage("key:a"); u.TPMUsed != 100 {
		t.Fatalf("tpm used = %d, want 100", u.TPMUsed)
	}
	l2, d := m.Acquire(bg, s, 300)
	if d != nil {
		t.Fatalf("should fit after reconcile: %+v", d)
	}
	l2.Reconcile(2000)
	if u := m.Usage("key:a"); u.TPMUsed != 2100 {
		t.Fatalf("tpm used = %d, want 2100", u.TPMUsed)
	}
	if _, d = m.Acquire(bg, s, 1); d == nil || d.Reason != ReasonTPM {
		t.Fatalf("overshoot must block further admission, got %+v", d)
	}
	if st := m.Stats(); st.DeniedTPM != 2 || st.ReconcileTokensAdj != -700+1700 {
		t.Fatalf("stats %+v", st)
	}
}

func TestRedisTPMPermanentDenial(t *testing.T) {
	m := node(t, redistest.Start(t), nil)
	_, d := m.Acquire(bg, subj("k", Limits{TPM: 100}), 101)
	if d == nil || !d.Permanent || d.Reason != ReasonTPM || d.Needed != 101 {
		t.Fatalf("a request bigger than the whole TPM can never pass: %+v", d)
	}
}

func TestRedisReconcileStaleBucketRefundIgnored(t *testing.T) {
	clk := newClock()
	m := node(t, redistest.Start(t), withClock(clk))
	s := subj("k", Limits{TPM: 1000})
	l, _ := m.Acquire(bg, s, 500)
	clk.Advance(2 * time.Minute)
	l2, _ := m.Acquire(bg, s, 100)
	l.Reconcile(0) // refund of an expired bucket must not eat into the new one
	if u := m.Usage("k"); u.TPMUsed != 100 {
		t.Fatalf("used %d want 100", u.TPMUsed)
	}
	l2.Release()
}

func TestRedisConcurrencyCapAndRelease(t *testing.T) {
	m := node(t, redistest.Start(t), nil)
	s := subj("key:a", Limits{MaxConcurrent: 2})
	l1, _ := m.Acquire(bg, s, 0)
	l2, _ := m.Acquire(bg, s, 0)
	_, d := m.Acquire(bg, s, 0)
	if d == nil || d.Reason != ReasonConcurrency || d.RetryAfter <= 0 || d.Limit != 2 || d.Used != 2 {
		t.Fatalf("want concurrency denial, got %+v", d)
	}
	l1.Release()
	l1.Release() // idempotent
	l3, d := m.Acquire(bg, s, 0)
	if d != nil {
		t.Fatalf("slot should be free: %+v", d)
	}
	if _, d = m.Acquire(bg, s, 0); d == nil {
		t.Fatal("double Release freed two slots")
	}
	l2.Release()
	l3.Release()
	if u := m.Usage("key:a"); u.InFlight != 0 {
		t.Fatalf("leaked slots: %+v", u)
	}
	if st := m.Stats(); st.InFlight != 0 {
		t.Fatalf("stats inflight %d", st.InFlight)
	}
}

func TestRedisUnlimitedSubjectIsNotTracked(t *testing.T) {
	srv := redistest.Start(t)
	m := node(t, srv, nil)
	for i := 0; i < 100; i++ {
		l, d := m.Acquire(bg, subj("key:free", Limits{}), 1<<40)
		if d != nil {
			t.Fatal(d)
		}
		l.Release()
	}
	if n := m.c.R().DBSize(bg).Val(); n != 0 {
		t.Fatalf("unlimited subjects must not write to Redis, db has %d keys", n)
	}
}

func TestRedisInfoMatchesMemory(t *testing.T) {
	// Same traffic through Memory and Redis must yield the same Info (x-ratelimit-* headers).
	clk1, clk2 := newClock(), newClock()
	mem := NewMemory(MemoryOptions{Now: clk1.Now})
	rd := node(t, redistest.Start(t), withClock(clk2))
	subs := []Subject{{ID: "key:a", Limits: Limits{RPM: 10, TPM: 1000, MaxConcurrent: 4}}, {ID: "user:1", Limits: Limits{RPM: 3, TPM: 5000, MaxConcurrent: 10}}}
	for i := 0; i < 3; i++ {
		lm, dm := mem.Acquire(bg, subs, 100)
		lr, dr := rd.Acquire(bg, subs, 100)
		if dm != nil || dr != nil {
			t.Fatal(dm, dr)
		}
		if lm.Info() != lr.Info() {
			t.Fatalf("iteration %d: memory %+v != redis %+v", i, lm.Info(), lr.Info())
		}
		clk1.Advance(2 * time.Second)
		clk2.Advance(2 * time.Second)
	}
	// the 4th request trips user:1's RPM; Info (computed over all subjects) must match too
	_, dm := mem.Acquire(bg, subs, 100)
	_, dr := rd.Acquire(bg, subs, 100)
	if dm == nil || dr == nil || dm.Reason != dr.Reason || dm.SubjectID != dr.SubjectID || dm.Info != dr.Info || dm.Used != dr.Used {
		t.Fatalf("denial differs:\nmemory %+v\nredis  %+v", dm, dr)
	}
}

// ---------------------------------------------------------------- multi-node

// (a) RPM is global: three nodes together never exceed the limit, and use all of it.
func TestRedisMultiNodeRPMIsGlobal(t *testing.T) {
	srv := redistest.Start(t)
	clk := newClock()
	nodes := []*Redis{node(t, srv, withClock(clk)), node(t, srv, withClock(clk)), node(t, srv, withClock(clk))}
	const rpm = 30
	s := subj("key:shared", Limits{RPM: rpm})
	var admitted, denied atomic.Int64
	var wg sync.WaitGroup
	for g := 0; g < 12; g++ {
		wg.Add(1)
		go func(n *Redis) {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				l, d := n.Acquire(bg, s, 0)
				if d != nil {
					if d.Reason != ReasonRPM {
						t.Errorf("unexpected denial %+v", d)
					}
					denied.Add(1)
					continue
				}
				admitted.Add(1)
				l.Release()
			}
		}(nodes[g%3])
	}
	wg.Wait()
	if admitted.Load() != rpm || denied.Load() != 120-rpm {
		t.Fatalf("admitted %d denied %d, want exactly %d/%d", admitted.Load(), denied.Load(), rpm, 120-rpm)
	}
	for i, n := range nodes {
		if u := n.Usage("key:shared"); u.RPMUsed != rpm {
			t.Fatalf("node %d sees RPMUsed=%d, want the global %d", i, u.RPMUsed, rpm)
		}
	}
	sum := int64(0)
	for _, n := range nodes {
		sum += n.Stats().Admitted
	}
	if sum != rpm {
		t.Fatalf("per-node Stats are local; their sum must equal the global admitted count: %d", sum)
	}
	// the window slides for everybody
	clk.Advance(61 * time.Second)
	l, d := nodes[1].Acquire(bg, s, 0)
	if d != nil {
		t.Fatalf("window should have slid: %+v", d)
	}
	l.Release()
}

// (b) Concurrency slots are global, and a crashed node's slots are reclaimed after the TTL.
func TestRedisMultiNodeConcurrencyAndCrashRecovery(t *testing.T) {
	srv := redistest.Start(t)
	ttl := func(_ *redisx.Config, o *RedisOptions) {
		o.SlotTTL, o.HeartbeatInterval = time.Second, 250*time.Millisecond
	}
	a, b, c := node(t, srv, ttl), node(t, srv, ttl), node(t, srv, ttl)
	s := subj("key:k", Limits{MaxConcurrent: 3})

	la, d := a.Acquire(bg, s, 0)
	if d != nil {
		t.Fatal(d)
	}
	lb, d := b.Acquire(bg, s, 0)
	if d != nil {
		t.Fatal(d)
	}
	lc1, d := c.Acquire(bg, s, 0)
	if d != nil {
		t.Fatal(d)
	}
	for i, n := range []*Redis{a, b, c} {
		if _, d := n.Acquire(bg, s, 0); d == nil || d.Reason != ReasonConcurrency || d.Used != 3 {
			t.Fatalf("node %d must see the 3 global slots: %+v", i, d)
		}
	}
	// cross-node release frees a slot for everybody
	la.Release()
	lb2, d := b.Acquire(bg, s, 0)
	if d != nil {
		t.Fatalf("slot released on node a must be usable on node b: %+v", d)
	}

	// Heartbeat: leases older than several TTLs stay valid while their node is alive.
	time.Sleep(2500 * time.Millisecond)
	if u := a.Usage("key:k"); u.InFlight != 3 {
		t.Fatalf("live leases must survive past the TTL thanks to the heartbeat: %+v", u)
	}
	if _, d := a.Acquire(bg, s, 0); d == nil {
		t.Fatal("heartbeat did not keep the slots")
	}

	// node c "crashes": no Release, no more heartbeats (Close only stops the heartbeat goroutine).
	c.Close()
	_ = lc1
	deadline := time.Now().Add(5 * time.Second)
	for {
		if u := a.Usage("key:k"); u.InFlight == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("crashed node's slot was not reclaimed: %+v", a.Usage("key:k"))
		}
		time.Sleep(100 * time.Millisecond)
	}
	// ...and the surviving nodes' leases were not touched
	if _, d := a.Acquire(bg, s, 0); d != nil {
		t.Fatalf("freed slot must be usable: %+v", d)
	}
	lb.Release()
	lb2.Release()
}

// (c) Multi-subject admission is all-or-nothing, also across nodes and under load.
func TestRedisMultiSubjectAtomicity(t *testing.T) {
	srv := redistest.Start(t)
	a, b := node(t, srv, nil), node(t, srv, nil)
	subs := []Subject{{ID: "key:a", Limits: Limits{RPM: 100, TPM: 10000, MaxConcurrent: 10}}, {ID: "user:1", Limits: Limits{RPM: 1}}}
	l, d := a.Acquire(bg, subs, 10)
	if d != nil {
		t.Fatal(d)
	}
	l.Release()
	if _, d = b.Acquire(bg, subs, 10); d == nil || d.SubjectID != "user:1" || d.Reason != ReasonRPM {
		t.Fatalf("want user denial on the other node, got %+v", d)
	}
	if u := a.Usage("key:a"); u.RPMUsed != 1 || u.TPMUsed != 10 || u.InFlight != 0 {
		t.Fatalf("denied request leaked a reservation on key:a: %+v", u)
	}

	// first subject fine, second subject refuses on concurrency: neither RPM, TPM nor slot of the first may move
	subs2 := []Subject{{ID: "key:b", Limits: Limits{RPM: 100, TPM: 10000, MaxConcurrent: 5}}, {ID: "user:2", Limits: Limits{MaxConcurrent: 1}}}
	hold, d := a.Acquire(bg, subs2, 50)
	if d != nil {
		t.Fatal(d)
	}
	if _, d = b.Acquire(bg, subs2, 50); d == nil || d.Reason != ReasonConcurrency || d.SubjectID != "user:2" {
		t.Fatalf("got %+v", d)
	}
	if u := b.Usage("key:b"); u.RPMUsed != 1 || u.TPMUsed != 50 || u.InFlight != 1 {
		t.Fatalf("key:b must only carry the first request: %+v", u)
	}
	hold.Release()

	// TPM on the second subject
	subs3 := []Subject{{ID: "key:c", Limits: Limits{RPM: 100}}, {ID: "user:3", Limits: Limits{TPM: 100}}}
	if _, d = a.Acquire(bg, subs3, 200); d == nil || d.Reason != ReasonTPM || !d.Permanent {
		t.Fatalf("got %+v", d)
	}
	if u := a.Usage("key:c"); u != (Usage{}) {
		t.Fatalf("key:c leaked: %+v", u)
	}

	// load: 3 nodes, user RPM is the bottleneck; key:z must end up with exactly the admitted count
	nodes := []*Redis{a, b, node(t, srv, nil)}
	load := []Subject{{ID: "key:z", Limits: Limits{RPM: 1000}}, {ID: "user:z", Limits: Limits{RPM: 40}}}
	var admitted atomic.Int64
	var wg sync.WaitGroup
	for g := 0; g < 9; g++ {
		wg.Add(1)
		go func(n *Redis) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if l, d := n.Acquire(bg, load, 0); d == nil {
					admitted.Add(1)
					l.Release()
				}
			}
		}(nodes[g%3])
	}
	wg.Wait()
	if admitted.Load() != 40 {
		t.Fatalf("admitted %d, want exactly the user limit 40", admitted.Load())
	}
	if u := a.Usage("key:z"); u.RPMUsed != 40 {
		t.Fatalf("key:z counted %d, want 40 (denied requests must not be counted)", u.RPMUsed)
	}
}

// (d) TPM estimate/reconcile is shared across nodes.
func TestRedisMultiNodeTPMReconcile(t *testing.T) {
	srv := redistest.Start(t)
	clk := newClock()
	a, b := node(t, srv, withClock(clk)), node(t, srv, withClock(clk))
	s := subj("key:t", Limits{TPM: 1000})
	la, d := a.Acquire(bg, s, 800)
	if d != nil {
		t.Fatal(d)
	}
	if _, d = b.Acquire(bg, s, 300); d == nil || d.Reason != ReasonTPM || d.Permanent || d.Used != 800 {
		t.Fatalf("node b must see node a's estimate: %+v", d)
	}
	la.Reconcile(100) // actual usage far below the estimate: refund is visible to node b
	if u := b.Usage("key:t"); u.TPMUsed != 100 {
		t.Fatalf("refund not visible on node b: %+v", u)
	}
	lb, d := b.Acquire(bg, s, 300)
	if d != nil {
		t.Fatalf("should fit on node b after node a refunded: %+v", d)
	}
	lb.Reconcile(1500) // overshoot charged fully, visible to node a
	if u := a.Usage("key:t"); u.TPMUsed != 100+1500 {
		t.Fatalf("overshoot not visible on node a: %+v", u)
	}
	if _, d = a.Acquire(bg, s, 1); d == nil || d.Reason != ReasonTPM {
		t.Fatalf("overshoot must block node a: %+v", d)
	}
	la.Release()
	lb.Release()
}

// ---------------------------------------------------------------- failure behaviour

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// (f) Redis dies: requests are still served from the node-local fallback; Redis returns: switch back.
func TestRedisOutageFailsOpenAndRecovers(t *testing.T) {
	srv := redistest.Start(t)
	a, b := node(t, srv, nil), node(t, srv, nil)
	a.c.StartMonitor()
	b.c.StartMonitor()
	s := subj("key:o", Limits{MaxConcurrent: 1, RPM: 5})

	// healthy: slot is global
	l0, d := a.Acquire(bg, s, 0)
	if d != nil {
		t.Fatal(d)
	}
	if _, d = b.Acquire(bg, s, 0); d == nil || d.Reason != ReasonConcurrency {
		t.Fatalf("slot must be global while healthy: %+v", d)
	}

	srv.Stop() // kill -9
	start := time.Now()
	l1, d := b.Acquire(bg, s, 0) // would be denied by Redis state (slot held by node a); the local fallback knows nothing about it
	if d != nil {
		t.Fatalf("fail-open: request must still be served while Redis is down: %+v", d)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("fallback took %v; a dead Redis must not stall requests", time.Since(start))
	}
	if !b.Degraded() {
		t.Fatal("limiter should report degraded")
	}
	if _, d = b.Acquire(bg, s, 0); d == nil || d.Reason != ReasonConcurrency {
		t.Fatalf("the fallback still enforces limits per node: %+v", d)
	}
	if st := b.Stats(); st.Fallback < 2 {
		t.Fatalf("fallback counter %+v", st)
	}
	// Release/Reconcile/Usage with Redis down must neither panic nor block
	t0 := time.Now()
	l0.Release()
	l0.Reconcile(10)
	l1.Release()
	_ = b.Usage("key:o")
	if time.Since(t0) > 2*time.Second {
		t.Fatalf("calls blocked for %v while Redis is down", time.Since(t0))
	}

	srv.Restart()
	waitFor(t, "limiter to leave degraded mode", func() bool { return !a.Degraded() && !b.Degraded() })
	// shared again: node a's lease is visible on node b
	la, d := a.Acquire(bg, s, 0)
	if d != nil {
		t.Fatal(d)
	}
	if _, d = b.Acquire(bg, s, 0); d == nil || d.Reason != ReasonConcurrency {
		t.Fatalf("limits must be shared again after recovery: %+v", d)
	}
	if u := b.Usage("key:o"); u.InFlight != 1 || u.RPMUsed != 1 {
		t.Fatalf("usage %+v", u)
	}
	la.Release()
	if u := b.Usage("key:o"); u.InFlight != 0 {
		t.Fatalf("usage %+v", u)
	}
}

func TestRedisOutageFailClosed(t *testing.T) {
	srv := redistest.Start(t)
	m := node(t, srv, func(c *redisx.Config, _ *RedisOptions) { c.FailMode = redisx.FailClosed })
	l, d := m.Acquire(bg, subj("key:x", Limits{RPM: 5}), 0)
	if d != nil {
		t.Fatal(d)
	}
	l.Release()
	srv.Stop()
	_, d = m.Acquire(bg, subj("key:x", Limits{RPM: 5}), 0)
	if d == nil || d.Reason != ReasonUnavailable || d.RetryAfter <= 0 {
		t.Fatalf("fail-closed must refuse with ReasonUnavailable, got %+v", d)
	}
	if st := m.Stats(); st.DeniedUnavailable == 0 {
		t.Fatalf("stats %+v", st)
	}
	// unlimited subjects need no state, so they are never refused
	if _, d := m.Acquire(bg, subj("key:free", Limits{}), 0); d != nil {
		t.Fatalf("unlimited subject refused: %+v", d)
	}
	srv.Restart()
	waitFor(t, "recovery", func() bool {
		l, d := m.Acquire(bg, subj("key:x", Limits{RPM: 5}), 0)
		if d == nil {
			l.Release()
		}
		return d == nil
	})
}

// Same traffic as TestConcurrentAcquireRespectsLimits in memory_test.go, but spread over 3 nodes.
func TestRedisConcurrentAcquireAcrossNodes(t *testing.T) {
	srv := redistest.Start(t)
	nodes := []*Redis{node(t, srv, nil), node(t, srv, nil), node(t, srv, nil)}
	const rpm, conc = 200, 7
	s := []Subject{{ID: "key:a", Limits: Limits{RPM: rpm, MaxConcurrent: conc}}, {ID: "user:1", Limits: Limits{RPM: 1000}}}
	var admitted, peak, cur atomic.Int64
	var wg sync.WaitGroup
	for g := 0; g < 30; g++ {
		wg.Add(1)
		go func(n *Redis) {
			defer wg.Done()
			for i := 0; i < 30; i++ {
				l, d := n.Acquire(bg, s, 5)
				if d != nil {
					continue
				}
				admitted.Add(1)
				c := cur.Add(1)
				for {
					p := peak.Load()
					if c <= p || peak.CompareAndSwap(p, c) {
						break
					}
				}
				time.Sleep(200 * time.Microsecond)
				cur.Add(-1)
				l.Reconcile(3)
				l.Release()
			}
		}(nodes[g%3])
	}
	wg.Wait()
	if admitted.Load() > rpm || admitted.Load() == 0 {
		t.Fatalf("admitted %d, rpm %d", admitted.Load(), rpm)
	}
	if peak.Load() > conc {
		t.Fatalf("peak concurrency across nodes %d > %d", peak.Load(), conc)
	}
	if u := nodes[0].Usage("key:a"); u.InFlight != 0 || u.RPMUsed != admitted.Load() || u.TPMUsed != admitted.Load()*3 {
		t.Fatalf("usage %+v admitted %d", u, admitted.Load())
	}
	var sum int64
	for _, n := range nodes {
		if st := n.Stats(); st.InFlight != 0 {
			t.Fatalf("stats %+v", st)
		}
		sum += n.Stats().Admitted
	}
	if sum != admitted.Load() {
		t.Fatalf("stats sum %d != admitted %d", sum, admitted.Load())
	}
}
