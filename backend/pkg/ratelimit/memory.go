package ratelimit

import (
	"container/list"
	"context"
	"sync"
	"time"
)

// windowSecs is the rolling window; usage is kept in 1-second buckets, so
// accounting is exact to the second and memory per subject is constant.
const windowSecs = 60

// MemoryOptions tune the in-memory limiter. The zero value is usable.
type MemoryOptions struct {
	// MaxSubjects bounds memory: when more subjects are tracked, the least recently
	// used idle ones (no in-flight request) are dropped. Default 100000 (~4 KB each worst case).
	// Dropping a subject forgets its rolling usage (fails open for that subject).
	MaxSubjects int
	// SweepInterval is how often idle, fully-expired subjects are removed. Default 30s.
	SweepInterval time.Duration
	// Now is the clock (tests).
	Now func() time.Time
}

type entry struct {
	id       string
	elem     *list.Element
	secs     [windowSecs]int64
	reqs     [windowSecs]int64
	toks     [windowSecs]int64
	inflight int64
	last     time.Time
}

// slot returns the bucket index for sec, resetting it if it still holds an older second.
func (e *entry) slot(sec int64) int {
	i := int(sec % windowSecs)
	if e.secs[i] != sec {
		e.secs[i], e.reqs[i], e.toks[i] = sec, 0, 0
	}
	return i
}

func inWindow(bucketSec, nowSec int64) bool {
	return bucketSec > nowSec-windowSecs && bucketSec <= nowSec
}

func (e *entry) used(nowSec int64) (reqs, toks int64) {
	for i := 0; i < windowSecs; i++ {
		if e.secs[i] != 0 && inWindow(e.secs[i], nowSec) {
			reqs += e.reqs[i]
			toks += e.toks[i]
		}
	}
	if toks < 0 {
		toks = 0
	}
	return reqs, toks
}

// retryAfter: how long until `need` more of the dimension fits under limit.
func (e *entry) retryAfter(nowSec, limit, need int64, tokens bool) time.Duration {
	reqs, toks := e.used(nowSec)
	used := reqs
	if tokens {
		used = toks
	}
	for s := nowSec - windowSecs + 1; s <= nowSec; s++ {
		i := int(s % windowSecs)
		if e.secs[i] != s {
			continue
		}
		v := e.reqs[i]
		if tokens {
			v = e.toks[i]
		}
		used -= v
		if used+need <= limit {
			d := s + windowSecs - nowSec
			if d < 1 {
				d = 1
			}
			return time.Duration(d) * time.Second
		}
	}
	return windowSecs * time.Second
}

// resetIn: time until all counted usage of the dimension has left the window.
func (e *entry) resetIn(nowSec int64, tokens bool) time.Duration {
	var newest int64
	for i := 0; i < windowSecs; i++ {
		s := e.secs[i]
		if s == 0 || !inWindow(s, nowSec) {
			continue
		}
		v := e.reqs[i]
		if tokens {
			v = e.toks[i]
		}
		if v != 0 && s > newest {
			newest = s
		}
	}
	if newest == 0 {
		return 0
	}
	return time.Duration(newest+windowSecs-nowSec) * time.Second
}

// Memory is a concurrency-safe, single-process Limiter.
type Memory struct {
	mu        sync.Mutex
	opt       MemoryOptions
	entries   map[string]*entry
	lru       *list.List // front = most recently used
	lastSweep time.Time

	stats    Stats
	inflight int64
}

// NewMemory builds an in-memory limiter.
func NewMemory(opt MemoryOptions) *Memory {
	if opt.MaxSubjects <= 0 {
		opt.MaxSubjects = 100000
	}
	if opt.SweepInterval <= 0 {
		opt.SweepInterval = 30 * time.Second
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	return &Memory{opt: opt, entries: map[string]*entry{}, lru: list.New(), lastSweep: opt.Now()}
}

var _ Limiter = (*Memory)(nil)

func (m *Memory) touch(e *entry, now time.Time) {
	e.last = now
	m.lru.MoveToFront(e.elem)
}

func (m *Memory) get(id string, now time.Time) *entry {
	if e, ok := m.entries[id]; ok {
		m.touch(e, now)
		return e
	}
	e := &entry{id: id, last: now}
	e.elem = m.lru.PushFront(e)
	m.entries[id] = e
	return e
}

func (m *Memory) remove(e *entry) {
	m.lru.Remove(e.elem)
	delete(m.entries, e.id)
}

// reap removes idle subjects: first the ones whose window is fully expired,
// then (only if still over the cap) the least recently used idle ones.
func (m *Memory) reap(now time.Time, force bool) {
	if force || now.Sub(m.lastSweep) >= m.opt.SweepInterval {
		m.lastSweep = now
		for el := m.lru.Back(); el != nil; {
			e := el.Value.(*entry)
			prev := el.Prev()
			if now.Sub(e.last) <= windowSecs*time.Second {
				break // everything in front of this is newer
			}
			if e.inflight == 0 {
				m.remove(e)
				m.stats.Evicted++
			}
			el = prev
		}
	}
	for len(m.entries) > m.opt.MaxSubjects {
		removed := false
		for el := m.lru.Back(); el != nil; el = el.Prev() {
			if e := el.Value.(*entry); e.inflight == 0 {
				m.remove(e)
				m.stats.Evicted++
				removed = true
				break
			}
		}
		if !removed {
			return // everything left is in flight; cannot shrink further
		}
	}
}

func (m *Memory) Acquire(_ context.Context, subs []Subject, tokens int64) (Lease, *Denial) {
	if tokens < 0 {
		tokens = 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.opt.Now()
	nowSec := now.Unix()
	m.reap(now, false)

	var ts []tracked
	for _, s := range subs {
		if s.Limits.IsZero() {
			continue
		}
		e := m.get(s.ID, now)
		ts = append(ts, tracked{e, s.Limits})
	}
	// phase 1: check everything, reserve nothing
	for _, t := range ts {
		reqs, toks := t.e.used(nowSec)
		den := func(r Reason, limit, used, need int64, retry time.Duration, perm bool) (Lease, *Denial) {
			switch r {
			case ReasonRPM:
				m.stats.DeniedRPM++
			case ReasonTPM:
				m.stats.DeniedTPM++
			default:
				m.stats.DeniedConcurrency++
			}
			return nil, &Denial{Reason: r, SubjectID: t.e.id, Limit: limit, Used: used, Needed: need,
				RetryAfter: retry, Permanent: perm, Info: infoOf(ts, nowSec)}
		}
		if t.lim.MaxConcurrent > 0 && t.e.inflight >= t.lim.MaxConcurrent {
			return den(ReasonConcurrency, t.lim.MaxConcurrent, t.e.inflight, 1, time.Second, false)
		}
		if t.lim.RPM > 0 && reqs+1 > t.lim.RPM {
			return den(ReasonRPM, t.lim.RPM, reqs, 1, t.e.retryAfter(nowSec, t.lim.RPM, 1, false), false)
		}
		if t.lim.TPM > 0 && tokens > 0 && toks+tokens > t.lim.TPM {
			perm := tokens > t.lim.TPM
			return den(ReasonTPM, t.lim.TPM, toks, tokens, t.e.retryAfter(nowSec, t.lim.TPM, tokens, true), perm)
		}
	}
	// phase 2: reserve
	ids := make([]string, 0, len(ts))
	for _, t := range ts {
		i := t.e.slot(nowSec)
		t.e.reqs[i]++
		t.e.toks[i] += tokens
		t.e.inflight++
		m.inflight++
		ids = append(ids, t.e.id)
	}
	m.stats.Admitted++
	m.reap(now, false)
	return &lease{m: m, ids: ids, est: tokens, sec: nowSec, info: infoOf(ts, nowSec)}, nil
}

type tracked struct {
	e   *entry
	lim Limits
}

// infoOf computes the tightest per-dimension view over the tracked subjects.
func infoOf(ts []tracked, nowSec int64) Info {
	var info Info
	bestReq, bestTok := int64(-1), int64(-1)
	for _, t := range ts {
		reqs, toks := t.e.used(nowSec)
		if t.lim.RPM > 0 {
			if rem := max64(t.lim.RPM-reqs, 0); bestReq < 0 || rem < bestReq {
				bestReq = rem
				info.LimitRequests, info.RemainingRequests = t.lim.RPM, rem
				info.ResetRequests = t.e.resetIn(nowSec, false)
			}
		}
		if t.lim.TPM > 0 {
			if rem := max64(t.lim.TPM-toks, 0); bestTok < 0 || rem < bestTok {
				bestTok = rem
				info.LimitTokens, info.RemainingTokens = t.lim.TPM, rem
				info.ResetTokens = t.e.resetIn(nowSec, true)
			}
		}
		if t.lim.MaxConcurrent > 0 && (info.LimitConcurrent == 0 || t.lim.MaxConcurrent-t.e.inflight < info.LimitConcurrent-info.InFlight) {
			info.LimitConcurrent, info.InFlight = t.lim.MaxConcurrent, t.e.inflight
		}
	}
	return info
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func (m *Memory) Usage(id string) Usage {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return Usage{}
	}
	r, t := e.used(m.opt.Now().Unix())
	return Usage{RPMUsed: r, TPMUsed: t, InFlight: e.inflight}
}

func (m *Memory) Stats() Stats {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.stats
	s.TrackedSubjects = int64(len(m.entries))
	s.InFlight = m.inflight
	return s
}

// lease implements Lease for Memory. All state is guarded by m.mu.
type lease struct {
	m          *Memory
	ids        []string
	est        int64
	sec        int64
	info       Info
	released   bool
	reconciled bool
}

func (l *lease) Info() Info { return l.info }

func (l *lease) Release() {
	l.m.mu.Lock()
	defer l.m.mu.Unlock()
	if l.released {
		return
	}
	l.released = true
	now := l.m.opt.Now()
	for _, id := range l.ids {
		if e, ok := l.m.entries[id]; ok {
			if e.inflight > 0 {
				e.inflight--
				l.m.inflight--
			}
			l.m.touch(e, now)
		}
	}
}

func (l *lease) Reconcile(actual int64) {
	if actual < 0 {
		actual = 0
	}
	l.m.mu.Lock()
	defer l.m.mu.Unlock()
	if l.reconciled {
		return
	}
	l.reconciled = true
	delta := actual - l.est
	if delta == 0 {
		return
	}
	nowSec := l.m.opt.Now().Unix()
	for _, id := range l.ids {
		e, ok := l.m.entries[id]
		if !ok {
			continue
		}
		target := l.sec
		stale := !inWindow(target, nowSec)
		if delta > 0 {
			if stale {
				target = nowSec
			}
			e.toks[e.slot(target)] += delta
			continue
		}
		// refund: only from the very bucket that was charged, and only if it still is that bucket
		if stale {
			continue
		}
		if i := int(target % windowSecs); e.secs[i] == target {
			refund := -delta
			if refund > e.toks[i] {
				refund = e.toks[i]
			}
			e.toks[i] -= refund
		}
	}
	l.m.stats.ReconcileTokensAdj += delta
}
