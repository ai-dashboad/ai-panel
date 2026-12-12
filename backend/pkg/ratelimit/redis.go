package ratelimit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/redisx"
	"github.com/redis/go-redis/v9"
)

// Redis is a Limiter whose state lives in Redis, so several gateway nodes share one RPM / TPM /
// concurrency budget per subject. It is semantically the same as Memory:
//
//   - admission is atomic over all subjects (one Lua script: check everything, then reserve
//     everything, or reserve nothing);
//   - RPM/TPM use the same 60 one-second buckets (a hash per subject: fields "r:<sec>" and "t:<sec>");
//   - Reconcile swaps the TPM estimate for the real figure in the very bucket that was charged;
//   - concurrency slots are members of a per-subject ZSET scored by their expiry time. Each node
//     heartbeats the slots of its in-flight requests; a node that crashes stops heartbeating and its
//     slots disappear after SlotTTL, instead of being held forever.
//
// All time arithmetic runs on the Redis server clock (TIME), so node clock skew does not matter
// (Options.Now overrides this for tests).
//
// While Redis is unreachable the limiter degrades to a node-local Memory limiter (fail-open, the
// default) or rejects with ReasonUnavailable (fail-closed); it switches back by itself once Redis
// answers again. Leases keep the backend they were issued by.
//
// Multi-key scripts touch several subjects at once, so this needs a single Redis (or
// primary/replica / Sentinel) endpoint; Redis Cluster would raise CROSSSLOT.
type Redis struct {
	c        *redisx.Client
	fb       *Memory
	ttl      time.Duration
	hb       time.Duration
	now      func() time.Time
	failMode redisx.FailMode

	mu     sync.Mutex
	active map[string]*redisLease

	stop chan struct{}
	once sync.Once

	admitted, deniedRPM, deniedTPM, deniedConc, deniedUnavail, fallback, reconcileAdj, inflight atomic.Int64
}

// RedisOptions configure the Redis limiter.
type RedisOptions struct {
	Client *redisx.Client
	// Fallback is the node-local limiter used while Redis is down. Default: a new Memory.
	Fallback *Memory
	// SlotTTL is how long a concurrency slot survives without a heartbeat (default 30s). This bounds
	// how long a crashed node can keep slots occupied.
	SlotTTL time.Duration
	// HeartbeatInterval is how often this node extends its in-flight slots (default SlotTTL/3).
	HeartbeatInterval time.Duration
	// FailMode overrides the client's fail mode when non-empty.
	FailMode redisx.FailMode
	// Now replaces the Redis server clock (tests with a fake clock). nil = server TIME.
	Now func() time.Time
}

// NewRedis builds a Redis-backed limiter and starts its slot heartbeat. Call Close to stop it.
func NewRedis(opt RedisOptions) *Redis {
	if opt.SlotTTL <= 0 {
		opt.SlotTTL = 30 * time.Second
	}
	if opt.HeartbeatInterval <= 0 {
		opt.HeartbeatInterval = opt.SlotTTL / 3
	}
	if opt.Fallback == nil {
		opt.Fallback = NewMemory(MemoryOptions{})
	}
	fm := opt.FailMode
	if fm == "" {
		fm = opt.Client.FailMode()
	}
	r := &Redis{c: opt.Client, fb: opt.Fallback, ttl: opt.SlotTTL, hb: opt.HeartbeatInterval, now: opt.Now,
		failMode: fm, active: map[string]*redisLease{}, stop: make(chan struct{})}
	go r.heartbeatLoop()
	return r
}

var _ Limiter = (*Redis)(nil)

// Close stops the heartbeat. Slots of still-running requests then expire after SlotTTL, exactly like a crash.
func (r *Redis) Close() { r.once.Do(func() { close(r.stop) }) }

// Degraded reports whether Redis is currently considered unreachable.
func (r *Redis) Degraded() bool { return r.c.Down() }

// ---------------------------------------------------------------- Lua

// The window length (60) must match windowSecs in memory.go.
const luaPrelude = `
local WIN = 60
local now = tonumber(ARGV[1])
if now == 0 then
  local t = redis.call('TIME')
  now = t[1] * 1000 + math.floor(t[2] / 1000)
end
local nowSec = math.floor(now / 1000)
`

// KEYS: per subject i: KEYS[2i-1] window hash, KEYS[2i] concurrency zset.
// ARGV: 1 nowMs(0=server), 2 tokens, 3 slotTTLms, 4 leaseId, 5 n, then per subject: rpm, tpm, maxConc.
// Returns: {ok, denyIdx, reason(1 rpm,2 tpm,3 conc), used, retrySec, permanent, nowSec, 0,
//
//	then per subject: reqs, toks, inflight, resetReqSec, resetTokSec}
var acquireScript = redis.NewScript(luaPrelude + `
local tokens = tonumber(ARGV[2])
local ttl = tonumber(ARGV[3])
local lease = ARGV[4]
local n = tonumber(ARGV[5])

local function hdel_all(key, fields)
  local i = 1
  while i <= #fields do
    local j = math.min(i + 99, #fields)
    redis.call('HDEL', key, unpack(fields, i, j))
    i = j + 1
  end
end

local subs = {}
for i = 1, n do
  local wk, ck = KEYS[2 * i - 1], KEYS[2 * i]
  local b = 5 + (i - 1) * 3
  local s = { wk = wk, ck = ck, rpm = tonumber(ARGV[b + 1]), tpm = tonumber(ARGV[b + 2]), conc = tonumber(ARGV[b + 3]),
              r = {}, t = {}, reqs = 0, toks = 0 }
  local flat = redis.call('HGETALL', wk)
  local stale = {}
  for j = 1, #flat, 2 do
    local f = flat[j]
    local sec = tonumber(string.sub(f, 3))
    local v = tonumber(flat[j + 1])
    if sec == nil or sec <= nowSec - WIN then
      stale[#stale + 1] = f
    elseif sec <= nowSec then
      if string.sub(f, 1, 1) == 'r' then
        s.r[sec] = v; s.reqs = s.reqs + v
      else
        s.t[sec] = v; s.toks = s.toks + v
      end
    end
  end
  if #stale > 0 then hdel_all(wk, stale) end
  if s.toks < 0 then s.toks = 0 end
  redis.call('ZREMRANGEBYSCORE', ck, '-inf', now)
  s.inflight = redis.call('ZCARD', ck)
  subs[i] = s
end

local function retry_after(by, used, limit, need)
  for sec = nowSec - WIN + 1, nowSec do
    local v = by[sec]
    if v ~= nil then
      used = used - v
      if used + need <= limit then
        local d = sec + WIN - nowSec
        if d < 1 then d = 1 end
        return d
      end
    end
  end
  return WIN
end

local function reset_in(by)
  local newest = 0
  for sec, v in pairs(by) do
    if v ~= 0 and sec > newest then newest = sec end
  end
  if newest == 0 then return 0 end
  return newest + WIN - nowSec
end

local deny, reason, usedv, retry, perm = 0, 0, 0, 0, 0
for i = 1, n do
  local s = subs[i]
  if s.conc > 0 and s.inflight >= s.conc then
    deny, reason, usedv, retry = i, 3, s.inflight, 1
    break
  end
  if s.rpm > 0 and s.reqs + 1 > s.rpm then
    deny, reason, usedv, retry = i, 1, s.reqs, retry_after(s.r, s.reqs, s.rpm, 1)
    break
  end
  if s.tpm > 0 and tokens > 0 and s.toks + tokens > s.tpm then
    deny, reason, usedv, retry = i, 2, s.toks, retry_after(s.t, s.toks, s.tpm, tokens)
    if tokens > s.tpm then perm = 1 end
    break
  end
end

if deny == 0 then
  for i = 1, n do
    local s = subs[i]
    redis.call('HINCRBY', s.wk, 'r:' .. nowSec, 1)
    if tokens > 0 then redis.call('HINCRBY', s.wk, 't:' .. nowSec, tokens) end
    redis.call('PEXPIRE', s.wk, 2 * WIN * 1000)
    redis.call('ZADD', s.ck, now + ttl, lease)
    redis.call('PEXPIRE', s.ck, 2 * ttl)
    s.reqs = s.reqs + 1
    s.toks = s.toks + tokens
    s.inflight = s.inflight + 1
    s.r[nowSec] = (s.r[nowSec] or 0) + 1
    if tokens > 0 then s.t[nowSec] = (s.t[nowSec] or 0) + tokens end
  end
end

local out = { deny == 0 and 1 or 0, deny, reason, usedv, retry, perm, nowSec, 0 }
for i = 1, n do
  local s = subs[i]
  out[#out + 1] = s.reqs
  out[#out + 1] = s.toks
  out[#out + 1] = s.inflight
  out[#out + 1] = reset_in(s.r)
  out[#out + 1] = reset_in(s.t)
end
return out
`)

// KEYS: window hashes. ARGV: 1 nowMs, 2 delta, 3 leaseSec.
var reconcileScript = redis.NewScript(luaPrelude + `
local delta = tonumber(ARGV[2])
local sec = tonumber(ARGV[3])
local stale = not (sec > nowSec - WIN and sec <= nowSec)
for i = 1, #KEYS do
  local wk = KEYS[i]
  if delta > 0 then
    local target = sec
    if stale then target = nowSec end
    redis.call('HINCRBY', wk, 't:' .. target, delta)
    redis.call('PEXPIRE', wk, 2 * WIN * 1000)
  elseif not stale then
    local cur = redis.call('HGET', wk, 't:' .. sec)
    if cur then
      local refund = -delta
      cur = tonumber(cur)
      if refund > cur then refund = cur end
      if refund > 0 then redis.call('HINCRBY', wk, 't:' .. sec, -refund) end
    end
  end
end
return 1
`)

// KEYS: concurrency zsets. ARGV: 1 lease id.
var releaseScript = redis.NewScript(`
for i = 1, #KEYS do redis.call('ZREM', KEYS[i], ARGV[1]) end
return 1
`)

// KEYS: concurrency zsets. ARGV: 1 nowMs, 2 ttlMs, 2+i = lease id for KEYS[i]. Only extends slots that still exist.
var heartbeatScript = redis.NewScript(luaPrelude + `
local ttl = tonumber(ARGV[2])
for i = 1, #KEYS do
  redis.call('ZADD', KEYS[i], 'XX', now + ttl, ARGV[2 + i])
  redis.call('PEXPIRE', KEYS[i], 2 * ttl)
end
return 1
`)

// KEYS: window hash, concurrency zset. Returns {reqs, toks, inflight}.
var usageScript = redis.NewScript(luaPrelude + `
local reqs, toks = 0, 0
local flat = redis.call('HGETALL', KEYS[1])
for j = 1, #flat, 2 do
  local f = flat[j]
  local sec = tonumber(string.sub(f, 3))
  local v = tonumber(flat[j + 1])
  if sec ~= nil and sec > nowSec - WIN and sec <= nowSec then
    if string.sub(f, 1, 1) == 'r' then reqs = reqs + v else toks = toks + v end
  end
end
if toks < 0 then toks = 0 end
redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', now)
return { reqs, toks, redis.call('ZCARD', KEYS[2]) }
`)

// ---------------------------------------------------------------- Limiter

func (r *Redis) nowMs() int64 {
	if r.now == nil {
		return 0
	}
	return r.now().UnixMilli()
}

func (r *Redis) wKey(id string) string { return r.c.Key("rl", id, "w") }
func (r *Redis) cKey(id string) string { return r.c.Key("rl", id, "c") }

func newLeaseID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// degraded serves one request while Redis is unusable.
func (r *Redis) degraded(ctx context.Context, subs []Subject, tokens int64, cause string) (Lease, *Denial) {
	if r.failMode == redisx.FailClosed {
		r.deniedUnavail.Add(1)
		r.c.Warn("limiter-closed", "rate limiter: Redis unavailable (%s) and %s=closed: rejecting requests with 503", cause, redisx.EnvFailMode)
		id := ""
		if len(subs) > 0 {
			id = subs[0].ID
		}
		return nil, &Denial{Reason: ReasonUnavailable, SubjectID: id, RetryAfter: time.Second}
	}
	r.fallback.Add(1)
	r.c.Warn("limiter-fallback", "rate limiter: Redis unavailable (%s): enforcing limits per node, in memory (fail-open); not shared across nodes until Redis is back", cause)
	return r.fb.Acquire(ctx, subs, tokens)
}

func (r *Redis) Acquire(ctx context.Context, subs []Subject, tokens int64) (Lease, *Denial) {
	if tokens < 0 {
		tokens = 0
	}
	var ts []Subject
	for _, s := range subs {
		if !s.Limits.IsZero() {
			ts = append(ts, s)
		}
	}
	if len(ts) == 0 {
		return r.fb.Acquire(ctx, subs, tokens) // nothing to track; no Redis round trip
	}
	if !r.c.Available() {
		return r.degraded(ctx, subs, tokens, "circuit open")
	}

	leaseID := newLeaseID()
	keys := make([]string, 0, 2*len(ts))
	args := make([]any, 0, 5+3*len(ts))
	args = append(args, r.nowMs(), tokens, r.ttl.Milliseconds(), leaseID, len(ts))
	for _, s := range ts {
		keys = append(keys, r.wKey(s.ID), r.cKey(s.ID))
		args = append(args, s.Limits.RPM, s.Limits.TPM, s.Limits.MaxConcurrent)
	}
	cctx, cancel := r.c.Ctx(ctx)
	res, err := acquireScript.Run(cctx, r.c.R(), keys, args...).Int64Slice()
	cancel()
	r.c.Report(err)
	if err != nil || len(res) < 8+5*len(ts) {
		cause := "script returned a malformed reply"
		if err != nil {
			cause = err.Error()
		}
		return r.degraded(ctx, subs, tokens, cause)
	}

	stats := make([][5]int64, len(ts))
	for i := range ts {
		copy(stats[i][:], res[8+5*i:8+5*i+5])
	}
	nowSec := res[6]
	info := infoFromStats(ts, stats, nowSec)
	if res[0] != 1 {
		s := ts[res[1]-1]
		d := &Denial{SubjectID: s.ID, Used: res[3], RetryAfter: time.Duration(res[4]) * time.Second, Permanent: res[5] == 1, Info: info}
		switch res[2] {
		case 1:
			d.Reason, d.Limit, d.Needed = ReasonRPM, s.Limits.RPM, 1
			r.deniedRPM.Add(1)
		case 2:
			d.Reason, d.Limit, d.Needed = ReasonTPM, s.Limits.TPM, tokens
			r.deniedTPM.Add(1)
		default:
			d.Reason, d.Limit, d.Needed = ReasonConcurrency, s.Limits.MaxConcurrent, 1
			r.deniedConc.Add(1)
		}
		return nil, d
	}

	l := &redisLease{r: r, id: leaseID, est: tokens, sec: nowSec, info: info}
	for _, s := range ts {
		l.wkeys = append(l.wkeys, r.wKey(s.ID))
		l.ckeys = append(l.ckeys, r.cKey(s.ID))
	}
	r.mu.Lock()
	r.active[leaseID] = l
	r.mu.Unlock()
	r.admitted.Add(1)
	r.inflight.Add(1)
	return l, nil
}

// infoFromStats mirrors Memory's infoOf over the per-subject figures returned by the script.
func infoFromStats(ts []Subject, st [][5]int64, nowSec int64) Info {
	var info Info
	bestReq, bestTok := int64(-1), int64(-1)
	for i, s := range ts {
		reqs, toks, inflight, resetReq, resetTok := st[i][0], st[i][1], st[i][2], st[i][3], st[i][4]
		if s.Limits.RPM > 0 {
			if rem := max64(s.Limits.RPM-reqs, 0); bestReq < 0 || rem < bestReq {
				bestReq = rem
				info.LimitRequests, info.RemainingRequests = s.Limits.RPM, rem
				info.ResetRequests = time.Duration(resetReq) * time.Second
			}
		}
		if s.Limits.TPM > 0 {
			if rem := max64(s.Limits.TPM-toks, 0); bestTok < 0 || rem < bestTok {
				bestTok = rem
				info.LimitTokens, info.RemainingTokens = s.Limits.TPM, rem
				info.ResetTokens = time.Duration(resetTok) * time.Second
			}
		}
		if s.Limits.MaxConcurrent > 0 && (info.LimitConcurrent == 0 || s.Limits.MaxConcurrent-inflight < info.LimitConcurrent-info.InFlight) {
			info.LimitConcurrent, info.InFlight = s.Limits.MaxConcurrent, inflight
		}
	}
	_ = nowSec
	return info
}

// Usage reads the cluster-wide figures from Redis; while Redis is down it reports the node-local ones.
func (r *Redis) Usage(id string) Usage {
	if !r.c.Available() {
		return r.fb.Usage(id)
	}
	ctx, cancel := r.c.Ctx(context.Background())
	defer cancel()
	res, err := usageScript.Run(ctx, r.c.R(), []string{r.wKey(id), r.cKey(id)}, r.nowMs()).Int64Slice()
	r.c.Report(err)
	if err != nil || len(res) != 3 {
		return r.fb.Usage(id)
	}
	return Usage{RPMUsed: res[0], TPMUsed: res[1], InFlight: res[2]}
}

// Stats are this node's counters (Redis-served and fallback-served requests combined). They are not
// cluster totals; use Usage for cluster-wide figures.
func (r *Redis) Stats() Stats {
	fs := r.fb.Stats()
	return Stats{
		Admitted:           r.admitted.Load() + fs.Admitted,
		DeniedRPM:          r.deniedRPM.Load() + fs.DeniedRPM,
		DeniedTPM:          r.deniedTPM.Load() + fs.DeniedTPM,
		DeniedConcurrency:  r.deniedConc.Load() + fs.DeniedConcurrency,
		Evicted:            fs.Evicted,
		TrackedSubjects:    fs.TrackedSubjects, // Redis-side subjects are not counted
		InFlight:           r.inflight.Load() + fs.InFlight,
		ReconcileTokensAdj: r.reconcileAdj.Load() + fs.ReconcileTokensAdj,
		DeniedUnavailable:  r.deniedUnavail.Load(),
		Fallback:           r.fallback.Load(),
	}
}

// ---------------------------------------------------------------- heartbeat

func (r *Redis) heartbeatLoop() {
	t := time.NewTicker(r.hb)
	defer t.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-t.C:
			r.heartbeat()
		}
	}
}

func (r *Redis) heartbeat() {
	if r.c.Down() {
		return
	}
	r.mu.Lock()
	var keys, members []string
	for id, l := range r.active {
		for _, ck := range l.ckeys {
			keys = append(keys, ck)
			members = append(members, id)
		}
	}
	r.mu.Unlock()
	const chunk = 256
	for i := 0; i < len(keys); i += chunk {
		j := i + chunk
		if j > len(keys) {
			j = len(keys)
		}
		args := []any{r.nowMs(), r.ttl.Milliseconds()}
		for _, m := range members[i:j] {
			args = append(args, m)
		}
		ctx, cancel := r.c.Ctx(context.Background())
		err := heartbeatScript.Run(ctx, r.c.R(), keys[i:j], args...).Err()
		cancel()
		r.c.Report(err)
		if err != nil {
			r.c.Warn("limiter-heartbeat", "rate limiter: slot heartbeat failed: %v (slots of in-flight requests may expire early)", err)
			return
		}
	}
}

// ---------------------------------------------------------------- lease

type redisLease struct {
	r     *Redis
	id    string
	wkeys []string
	ckeys []string
	est   int64
	sec   int64
	info  Info

	mu         sync.Mutex
	released   bool
	reconciled bool
}

func (l *redisLease) Info() Info { return l.info }

func (l *redisLease) Release() {
	l.mu.Lock()
	if l.released {
		l.mu.Unlock()
		return
	}
	l.released = true
	l.mu.Unlock()

	r := l.r
	r.mu.Lock()
	delete(r.active, l.id)
	r.mu.Unlock()
	r.inflight.Add(-1)

	if !r.c.Available() {
		return // the slot expires by itself after SlotTTL
	}
	for attempt := 0; attempt < 2; attempt++ {
		ctx, cancel := r.c.Ctx(context.Background()) // not the request ctx: it is usually already cancelled here
		err := releaseScript.Run(ctx, r.c.R(), l.ckeys, l.id).Err()
		cancel()
		r.c.Report(err)
		if err == nil {
			return
		}
		if !redisx.IsConnErr(err) {
			break
		}
	}
	r.c.Warn("limiter-release", "rate limiter: could not release concurrency slot %s; it will expire within %s", l.id, r.ttl)
}

func (l *redisLease) Reconcile(actual int64) {
	if actual < 0 {
		actual = 0
	}
	l.mu.Lock()
	if l.reconciled {
		l.mu.Unlock()
		return
	}
	l.reconciled = true
	l.mu.Unlock()
	delta := actual - l.est
	if delta == 0 {
		return
	}
	r := l.r
	if !r.c.Available() {
		return // keeps the admission estimate; errs on the side of counting more
	}
	ctx, cancel := r.c.Ctx(context.Background())
	defer cancel()
	err := reconcileScript.Run(ctx, r.c.R(), l.wkeys, r.nowMs(), delta, l.sec).Err()
	r.c.Report(err)
	if err != nil {
		r.c.Warn("limiter-reconcile", "rate limiter: token reconcile failed: %v", err)
		return
	}
	r.reconcileAdj.Add(delta)
}
