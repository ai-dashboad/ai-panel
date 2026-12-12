package ratelimit

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *fakeClock { return &fakeClock{t: time.Unix(1_700_000_000, 0)} }
func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func subj(id string, l Limits) []Subject { return []Subject{{ID: id, Limits: l}} }

var bg = context.Background()

func TestRPMSlidingWindow(t *testing.T) {
	clk := newClock()
	m := NewMemory(MemoryOptions{Now: clk.Now})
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
	// oldest request was at t0, now is t0+3s -> it leaves the window at t0+60 => 57s
	if d.RetryAfter != 57*time.Second {
		t.Fatalf("retry-after = %v, want 57s", d.RetryAfter)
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
	if u := m.Usage("key:a"); u.RPMUsed != 3 { // t1,t2,t3 + new - t0 expired... 3 live
		t.Fatalf("usage %+v", u)
	}
}

func TestDenyReservesNothing(t *testing.T) {
	m := NewMemory(MemoryOptions{Now: newClock().Now})
	subs := []Subject{{ID: "key:a", Limits: Limits{RPM: 100}}, {ID: "user:1", Limits: Limits{RPM: 1}}}
	l, d := m.Acquire(bg, subs, 10)
	if d != nil {
		t.Fatal(d)
	}
	l.Release()
	if _, d = m.Acquire(bg, subs, 10); d == nil || d.SubjectID != "user:1" {
		t.Fatalf("want user denial, got %+v", d)
	}
	if u := m.Usage("key:a"); u.RPMUsed != 1 || u.TPMUsed != 10 {
		t.Fatalf("denied request leaked a reservation on key:a: %+v", u)
	}
}

func TestTPMEstimateAndReconcile(t *testing.T) {
	clk := newClock()
	m := NewMemory(MemoryOptions{Now: clk.Now})
	s := subj("key:a", Limits{TPM: 1000})
	l1, d := m.Acquire(bg, s, 800)
	if d != nil {
		t.Fatal(d)
	}
	if _, d = m.Acquire(bg, s, 300); d == nil || d.Reason != ReasonTPM || d.Permanent {
		t.Fatalf("want transient tpm denial, got %+v", d)
	}
	l1.Reconcile(100) // actual much smaller: refund 700
	l1.Reconcile(900) // second call must be ignored
	if u := m.Usage("key:a"); u.TPMUsed != 100 {
		t.Fatalf("tpm used = %d, want 100", u.TPMUsed)
	}
	l2, d := m.Acquire(bg, s, 300)
	if d != nil {
		t.Fatalf("should fit after reconcile: %+v", d)
	}
	l2.Reconcile(2000) // actual larger than estimate: charged fully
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

func TestTPMPermanentDenial(t *testing.T) {
	m := NewMemory(MemoryOptions{Now: newClock().Now})
	_, d := m.Acquire(bg, subj("k", Limits{TPM: 100}), 101)
	if d == nil || !d.Permanent {
		t.Fatalf("a request bigger than the whole TPM can never pass: %+v", d)
	}
}

func TestReconcileStaleBucketRefundIgnored(t *testing.T) {
	clk := newClock()
	m := NewMemory(MemoryOptions{Now: clk.Now})
	s := subj("k", Limits{TPM: 1000})
	l, _ := m.Acquire(bg, s, 500)
	clk.Advance(2 * time.Minute) // reservation already left the window
	l2, _ := m.Acquire(bg, s, 100)
	l.Reconcile(0) // refund of an expired bucket must not eat into the new one
	if u := m.Usage("k"); u.TPMUsed != 100 {
		t.Fatalf("used %d want 100", u.TPMUsed)
	}
	l2.Release()
}

func TestConcurrencyCapAndRelease(t *testing.T) {
	m := NewMemory(MemoryOptions{Now: newClock().Now})
	s := subj("key:a", Limits{MaxConcurrent: 2})
	l1, _ := m.Acquire(bg, s, 0)
	l2, _ := m.Acquire(bg, s, 0)
	_, d := m.Acquire(bg, s, 0)
	if d == nil || d.Reason != ReasonConcurrency || d.RetryAfter <= 0 {
		t.Fatalf("want concurrency denial, got %+v", d)
	}
	l1.Release()
	l1.Release() // idempotent: must not free a second slot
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

func TestUnlimitedSubjectIsNotTracked(t *testing.T) {
	m := NewMemory(MemoryOptions{Now: newClock().Now})
	for i := 0; i < 1000; i++ {
		l, d := m.Acquire(bg, subj("key:free", Limits{}), 1<<40)
		if d != nil {
			t.Fatal(d)
		}
		l.Release()
	}
	if st := m.Stats(); st.TrackedSubjects != 0 {
		t.Fatalf("unlimited subjects must not consume memory: %+v", st)
	}
}

func TestEvictionBoundsMemoryAndKeepsInFlight(t *testing.T) {
	clk := newClock()
	m := NewMemory(MemoryOptions{MaxSubjects: 50, Now: clk.Now})
	pinned, d := m.Acquire(bg, subj("key:pinned", Limits{MaxConcurrent: 1}), 0)
	if d != nil {
		t.Fatal(d)
	}
	for i := 0; i < 500; i++ {
		l, d := m.Acquire(bg, subj(fmt.Sprintf("key:%d", i), Limits{RPM: 10}), 0)
		if d != nil {
			t.Fatal(d)
		}
		l.Release()
		clk.Advance(10 * time.Millisecond)
	}
	st := m.Stats()
	if st.TrackedSubjects > 50 {
		t.Fatalf("tracked %d > cap 50", st.TrackedSubjects)
	}
	if st.Evicted < 400 {
		t.Fatalf("evicted %d", st.Evicted)
	}
	// the in-flight subject survived eviction, so its cap still holds
	if _, d := m.Acquire(bg, subj("key:pinned", Limits{MaxConcurrent: 1}), 0); d == nil || d.Reason != ReasonConcurrency {
		t.Fatalf("in-flight subject was evicted: %+v", d)
	}
	pinned.Release()
}

func TestSweepDropsExpiredIdleSubjects(t *testing.T) {
	clk := newClock()
	m := NewMemory(MemoryOptions{SweepInterval: time.Second, Now: clk.Now})
	for i := 0; i < 20; i++ {
		l, _ := m.Acquire(bg, subj(fmt.Sprintf("k%d", i), Limits{RPM: 5}), 0)
		l.Release()
	}
	clk.Advance(3 * time.Minute)
	l, _ := m.Acquire(bg, subj("fresh", Limits{RPM: 5}), 0)
	l.Release()
	if n := m.Stats().TrackedSubjects; n != 1 {
		t.Fatalf("tracked %d after sweep, want 1", n)
	}
}

// Many goroutines hammer one subject: never more than RPM admitted, never more than N concurrent, no leaks.
func TestConcurrentAcquireRespectsLimits(t *testing.T) {
	m := NewMemory(MemoryOptions{})
	const rpm, conc = 200, 7
	s := []Subject{{ID: "key:a", Limits: Limits{RPM: rpm, MaxConcurrent: conc}}, {ID: "user:1", Limits: Limits{RPM: 1000}}}
	var admitted, peak, cur atomic.Int64
	var wg sync.WaitGroup
	for g := 0; g < 64; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				l, d := m.Acquire(bg, s, 5)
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
				time.Sleep(50 * time.Microsecond)
				cur.Add(-1)
				l.Reconcile(3)
				l.Release()
			}
		}()
	}
	wg.Wait()
	if admitted.Load() > rpm {
		t.Fatalf("admitted %d > rpm %d", admitted.Load(), rpm)
	}
	if peak.Load() > conc {
		t.Fatalf("peak concurrency %d > %d", peak.Load(), conc)
	}
	if u := m.Usage("key:a"); u.InFlight != 0 || u.RPMUsed != admitted.Load() {
		t.Fatalf("usage %+v admitted %d", u, admitted.Load())
	}
	if st := m.Stats(); st.InFlight != 0 || st.Admitted != admitted.Load() {
		t.Fatalf("stats %+v", st)
	}
}

func TestConfigResolution(t *testing.T) {
	c := Config{KeyDefault: Limits{RPM: 10, TPM: 20, MaxConcurrent: 3}}
	two, zero, neg := 2, 0, -5
	if l := c.KeyLimits(&two, nil, &zero); l != (Limits{RPM: 2, TPM: 20, MaxConcurrent: 3}) {
		t.Fatalf("%+v", l)
	}
	if l := c.KeyLimits(&neg, nil, nil); l != c.KeyDefault {
		t.Fatalf("%+v", l)
	}
}

func TestConfigFromEnv(t *testing.T) {
	if c := ConfigFromEnv(); c != BuiltinConfig() {
		t.Fatalf("unset env must give built-ins: %+v", c)
	}
	t.Setenv(EnvDefaultRPM, "0")
	t.Setenv(EnvDefaultTPM, "5000")
	t.Setenv(EnvDefaultConcurrency, "junk")
	t.Setenv(EnvUserRPM, "-1")
	c := ConfigFromEnv()
	if c.KeyDefault.RPM != 0 || c.KeyDefault.TPM != 5000 || c.KeyDefault.MaxConcurrent != BuiltinKeyConcurrency || c.User.RPM != BuiltinUserRPM {
		t.Fatalf("%+v", c)
	}
}

func TestSetHeaders(t *testing.T) {
	h := http.Header{}
	SetHeaders(h, Info{LimitRequests: 60, RemainingRequests: 0, ResetRequests: 12 * time.Second, LimitTokens: 1000, RemainingTokens: 10, ResetTokens: time.Minute}, true)
	for k, want := range map[string]string{
		"X-Ratelimit-Limit-Requests": "60", "X-Ratelimit-Remaining-Requests": "0", "X-Ratelimit-Reset-Requests": "12s",
		"X-Ratelimit-Limit-Tokens": "1000", "X-Ratelimit-Remaining-Tokens": "10", "Anthropic-Ratelimit-Requests-Limit": "60",
	} {
		if h.Get(k) != want {
			t.Errorf("%s = %q want %q", k, h.Get(k), want)
		}
	}
	h2 := http.Header{}
	SetHeaders(h2, Info{}, false)
	if len(h2) != 0 {
		t.Fatalf("unlimited must not emit headers: %v", h2)
	}
}
