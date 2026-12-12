// Package keypool selects an upstream API key for a provider (priority tiers + weighted
// random), enforces per-key limits (RPM sliding window, daily token quota) and runs the
// cooldown / circuit-breaker state machine fed by real traffic and active health probes.
//
// Runtime state lives behind the Store interface: in-memory by default (MemStore) or shared
// between gateway nodes through Redis (RedisStore, see docs/CLUSTER_STATE.md). The durable
// mirror (status, cooldown_until, last error class, usage) is written to t_provider_api_key / t_provider.
package keypool

import (
	"sync"
	"time"
)

// RecentWindow is how many recent outcomes feed the success-rate figure.
const RecentWindow = 50

// ErrClass is the coarse, secret-free classification of an upstream failure.
type ErrClass string

const (
	ClassNone        ErrClass = ""
	ClassRateLimited ErrClass = "rate_limited" // 429
	ClassServer      ErrClass = "server_error" // 5xx
	ClassTimeout     ErrClass = "timeout"
	ClassNetwork     ErrClass = "network"
	ClassAuth        ErrClass = "auth" // 401/403
	ClassOther       ErrClass = "other"
)

// State is the runtime health of one scope ("key:<id>", "legacy:<providerId>", "provider:<id>").
type State struct {
	CooldownUntil time.Time
	Failures      int // consecutive failures of any class
	AuthFailures  int // consecutive 401/403
	LastClass     ErrClass
	LastErrAt     time.Time
	Recent        []bool // last RecentWindow outcomes, oldest first (true = success)
}

// SuccessRate returns the success ratio over the recent window; ok is false without samples.
func (s State) SuccessRate() (rate float64, samples int, ok bool) {
	if len(s.Recent) == 0 {
		return 0, 0, false
	}
	n := 0
	for _, v := range s.Recent {
		if v {
			n++
		}
	}
	return float64(n) / float64(len(s.Recent)), len(s.Recent), true
}

// CoolingUntil reports the cooldown end when it is still in the future.
func (s State) CoolingUntil(now time.Time) (time.Time, bool) {
	if s.CooldownUntil.After(now) {
		return s.CooldownUntil, true
	}
	return time.Time{}, false
}

// Store holds the runtime state. Implementations must be safe for concurrent use and make
// Apply and Acquire atomic per scope (a Redis implementation would use Lua / MULTI).
type Store interface {
	Load(scope string) (State, bool)
	// Seed installs st only when the scope has no state yet (used to restore persisted cooldowns).
	Seed(scope string, st State)
	// Apply atomically mutates the scope state and returns the result.
	Apply(scope string, fn func(*State)) State
	// WindowCount returns the number of requests in the last window and the time they free up.
	WindowCount(scope string, now time.Time, window time.Duration) (count int, freesAt time.Time)
	// Acquire records one request when fewer than limit are in the window; otherwise it
	// returns ok=false and how long until a slot frees up. limit<=0 means unlimited.
	Acquire(scope string, limit int, now time.Time, window time.Duration) (ok bool, retryIn time.Duration)
}

type memScope struct {
	st  State
	win []time.Time
}

// MemStore is the default in-process Store.
type MemStore struct {
	mu sync.Mutex
	m  map[string]*memScope
}

// NewMemStore returns an empty in-memory store.
func NewMemStore() *MemStore { return &MemStore{m: map[string]*memScope{}} }

func (s *MemStore) get(scope string) *memScope {
	ms := s.m[scope]
	if ms == nil {
		ms = &memScope{}
		s.m[scope] = ms
	}
	return ms
}

func (s *MemStore) Load(scope string) (State, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ms, ok := s.m[scope]
	if !ok {
		return State{}, false
	}
	st := ms.st
	st.Recent = append([]bool(nil), st.Recent...)
	return st, true
}

func (s *MemStore) Seed(scope string, st State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m[scope]; !ok {
		s.m[scope] = &memScope{st: st}
	}
}

func (s *MemStore) Apply(scope string, fn func(*State)) State {
	s.mu.Lock()
	defer s.mu.Unlock()
	ms := s.get(scope)
	fn(&ms.st)
	if n := len(ms.st.Recent); n > RecentWindow {
		ms.st.Recent = append([]bool(nil), ms.st.Recent[n-RecentWindow:]...)
	}
	out := ms.st
	out.Recent = append([]bool(nil), out.Recent...)
	return out
}

func (ms *memScope) prune(now time.Time, window time.Duration) {
	cut := now.Add(-window)
	i := 0
	for i < len(ms.win) && !ms.win[i].After(cut) {
		i++
	}
	if i > 0 {
		ms.win = append(ms.win[:0], ms.win[i:]...)
	}
}

func (s *MemStore) WindowCount(scope string, now time.Time, window time.Duration) (int, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ms, ok := s.m[scope]
	if !ok {
		return 0, time.Time{}
	}
	ms.prune(now, window)
	if len(ms.win) == 0 {
		return 0, time.Time{}
	}
	return len(ms.win), ms.win[0].Add(window)
}

func (s *MemStore) Acquire(scope string, limit int, now time.Time, window time.Duration) (bool, time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ms := s.get(scope)
	if limit <= 0 {
		return true, 0
	}
	ms.prune(now, window)
	if len(ms.win) >= limit {
		return false, ms.win[0].Add(window).Sub(now)
	}
	ms.win = append(ms.win, now)
	return true, 0
}
