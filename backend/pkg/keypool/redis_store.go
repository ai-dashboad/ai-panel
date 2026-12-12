package keypool

import (
	"context"
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/redisx"
	"github.com/redis/go-redis/v9"
)

// stateTTL bounds how long the state of a scope nobody touches (e.g. a deleted key) stays in Redis.
const stateTTL = 30 * 24 * time.Hour

// applyRetries bounds the optimistic-lock (WATCH) retries of Apply under contention.
const applyRetries = 50

// RedisStore is a Store whose state is shared through Redis, so a cooldown or circuit-breaker trip
// seen by one gateway node is honoured by all of them, and a key's RPM window is global.
//
//   - State is one JSON string per scope: {prefix}kp:state:{scope}.
//   - Apply is optimistic: WATCH + GET, run fn locally, MULTI/SET/EXEC, retry when another node
//     wrote in between. fn may therefore run more than once and must be free of side effects
//     other than assigning to captured variables (Pool's closures are).
//   - The RPM window is a ZSET (score = request time in ms): {prefix}kp:win:{scope}; WindowCount and
//     Acquire are single Lua scripts, so check-and-record is atomic across nodes.
//
// While Redis is unreachable every call is served by the embedded MemStore (node-local state), and
// the store switches back by itself when Redis answers again. State written during an outage stays local.
type RedisStore struct {
	c    *redisx.Client
	fb   *MemStore
	node string
	seq  atomic.Int64
	// applyMu serialises Apply per scope inside this node (hashed into shards), so WATCH conflicts
	// only happen between nodes, not between goroutines of one node.
	applyMu [64]sync.Mutex
}

// NewRedisStore builds a Redis-backed Store. fallback may be nil (a fresh MemStore is used).
func NewRedisStore(c *redisx.Client, fallback *MemStore) *RedisStore {
	if fallback == nil {
		fallback = NewMemStore()
	}
	var b [6]byte
	_, _ = crand.Read(b[:])
	return &RedisStore{c: c, fb: fallback, node: hex.EncodeToString(b[:])}
}

var _ Store = (*RedisStore)(nil)

// Degraded reports whether Redis is currently considered unreachable.
func (s *RedisStore) Degraded() bool { return s.c.Down() }

func (s *RedisStore) stateKey(scope string) string { return s.c.Key("kp", "state", scope) }
func (s *RedisStore) winKey(scope string) string   { return s.c.Key("kp", "win", scope) }

// wire is the JSON form of State (times as unix ms, 0 = unset; Recent as a string of '1'/'0').
type wire struct {
	CooldownUntil int64    `json:"cd,omitempty"`
	Failures      int      `json:"f,omitempty"`
	AuthFailures  int      `json:"af,omitempty"`
	LastClass     ErrClass `json:"lc,omitempty"`
	LastErrAt     int64    `json:"le,omitempty"`
	Recent        string   `json:"r,omitempty"`
}

func ms(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func fromMs(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.UnixMilli(v)
}

func encodeState(st State) []byte {
	w := wire{CooldownUntil: ms(st.CooldownUntil), Failures: st.Failures, AuthFailures: st.AuthFailures,
		LastClass: st.LastClass, LastErrAt: ms(st.LastErrAt)}
	if len(st.Recent) > 0 {
		b := make([]byte, len(st.Recent))
		for i, ok := range st.Recent {
			b[i] = '0'
			if ok {
				b[i] = '1'
			}
		}
		w.Recent = string(b)
	}
	out, _ := json.Marshal(w)
	return out
}

func decodeState(raw []byte) State {
	var w wire
	if err := json.Unmarshal(raw, &w); err != nil {
		return State{} // corrupt value: treat as "no state" rather than failing requests
	}
	st := State{CooldownUntil: fromMs(w.CooldownUntil), Failures: w.Failures, AuthFailures: w.AuthFailures,
		LastClass: w.LastClass, LastErrAt: fromMs(w.LastErrAt)}
	for _, ch := range w.Recent {
		st.Recent = append(st.Recent, ch == '1')
	}
	return st
}

func trimRecent(st *State) {
	if n := len(st.Recent); n > RecentWindow {
		st.Recent = append([]bool(nil), st.Recent[n-RecentWindow:]...)
	}
}

func (s *RedisStore) Load(scope string) (State, bool) {
	if !s.c.Available() {
		return s.fb.Load(scope)
	}
	ctx, cancel := s.c.Ctx(context.Background())
	defer cancel()
	raw, err := s.c.R().Get(ctx, s.stateKey(scope)).Bytes()
	s.c.Report(err)
	if errors.Is(err, redis.Nil) {
		return State{}, false
	}
	if err != nil {
		return s.fb.Load(scope)
	}
	return decodeState(raw), true
}

func (s *RedisStore) Seed(scope string, st State) {
	if !s.c.Available() {
		s.fb.Seed(scope, st)
		return
	}
	trimRecent(&st)
	ctx, cancel := s.c.Ctx(context.Background())
	defer cancel()
	err := s.c.R().SetNX(ctx, s.stateKey(scope), encodeState(st), stateTTL).Err()
	s.c.Report(err)
	if err != nil {
		s.fb.Seed(scope, st)
	}
}

func (s *RedisStore) Apply(scope string, fn func(*State)) State {
	if !s.c.Available() {
		return s.fb.Apply(scope, fn)
	}
	key := s.stateKey(scope)
	h := fnv.New32a()
	_, _ = h.Write([]byte(scope))
	mu := &s.applyMu[h.Sum32()%uint32(len(s.applyMu))]
	mu.Lock()
	defer mu.Unlock()
	for attempt := 0; attempt < applyRetries; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 3*s.c.Config().Timeout)
		var out State
		err := s.c.R().Watch(ctx, func(tx *redis.Tx) error {
			var st State
			raw, err := tx.Get(ctx, key).Bytes()
			switch {
			case err == nil:
				st = decodeState(raw)
			case errors.Is(err, redis.Nil):
			default:
				return err
			}
			fn(&st)
			trimRecent(&st)
			out = st
			_, err = tx.TxPipelined(ctx, func(p redis.Pipeliner) error {
				p.Set(ctx, key, encodeState(st), stateTTL)
				return nil
			})
			return err
		}, key)
		cancel()
		if err == nil {
			s.c.Report(nil)
			out.Recent = append([]bool(nil), out.Recent...)
			return out
		}
		if errors.Is(err, redis.TxFailedErr) {
			// another node won the race: back off a little (jittered, growing) and retry
			time.Sleep(time.Duration(rand.IntN(1<<min(attempt/4+1, 5))+1) * time.Millisecond)
			continue
		}
		s.c.Report(err)
		break
	}
	s.c.Warn("keypool-apply", "keypool: could not update shared state of %s (contention or Redis error); applied to node-local state only", scope)
	return s.fb.Apply(scope, fn)
}

// windowCountScript: KEYS[1] zset; ARGV nowMs, windowMs. Returns {count, oldestScoreMs}.
var windowCountScript = redis.NewScript(`
local now, win = tonumber(ARGV[1]), tonumber(ARGV[2])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - win)
local n = redis.call('ZCARD', KEYS[1])
if n == 0 then return {0, 0} end
local first = redis.call('ZRANGE', KEYS[1], 0, 0, 'WITHSCORES')
return {n, tonumber(first[2])}
`)

// acquireScript: KEYS[1] zset; ARGV nowMs, windowMs, limit, member. Returns {1, 0} or {0, retryMs}.
var acquireScript = redis.NewScript(`
local now, win, limit = tonumber(ARGV[1]), tonumber(ARGV[2]), tonumber(ARGV[3])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - win)
local n = redis.call('ZCARD', KEYS[1])
if n >= limit then
  local first = redis.call('ZRANGE', KEYS[1], 0, 0, 'WITHSCORES')
  local retry = tonumber(first[2]) + win - now
  if retry < 1 then retry = 1 end
  return {0, retry}
end
redis.call('ZADD', KEYS[1], now, ARGV[4])
redis.call('PEXPIRE', KEYS[1], win + 60000)
return {1, 0}
`)

func (s *RedisStore) WindowCount(scope string, now time.Time, window time.Duration) (int, time.Time) {
	if !s.c.Available() {
		return s.fb.WindowCount(scope, now, window)
	}
	ctx, cancel := s.c.Ctx(context.Background())
	defer cancel()
	res, err := windowCountScript.Run(ctx, s.c.R(), []string{s.winKey(scope)}, now.UnixMilli(), window.Milliseconds()).Int64Slice()
	s.c.Report(err)
	if err != nil || len(res) != 2 {
		return s.fb.WindowCount(scope, now, window)
	}
	if res[0] == 0 {
		return 0, time.Time{}
	}
	return int(res[0]), time.UnixMilli(res[1]).Add(window)
}

func (s *RedisStore) Acquire(scope string, limit int, now time.Time, window time.Duration) (bool, time.Duration) {
	if limit <= 0 {
		return true, 0
	}
	if !s.c.Available() {
		return s.fb.Acquire(scope, limit, now, window)
	}
	member := fmt.Sprintf("%d-%s-%d", now.UnixMilli(), s.node, s.seq.Add(1))
	ctx, cancel := s.c.Ctx(context.Background())
	defer cancel()
	res, err := acquireScript.Run(ctx, s.c.R(), []string{s.winKey(scope)}, now.UnixMilli(), window.Milliseconds(), limit, member).Int64Slice()
	s.c.Report(err)
	if err != nil || len(res) != 2 {
		return s.fb.Acquire(scope, limit, now, window)
	}
	if res[0] == 1 {
		return true, 0
	}
	return false, time.Duration(res[1]) * time.Millisecond
}

// SetDefaultStore makes For(db) create pools on st instead of a private MemStore (nil restores the default).
// Call it before the first For(db), i.e. at start-up.
func SetDefaultStore(st Store) {
	regMu.Lock()
	defaultStore = st
	regMu.Unlock()
}
