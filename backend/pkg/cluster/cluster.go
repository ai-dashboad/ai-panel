// Package cluster decides where limiter and key-pool runtime state lives: in this process
// (default) or in Redis, shared by every gateway node (AI_PANEL_REDIS_URL set).
// See docs/CLUSTER_STATE.md.
package cluster

import (
	"context"
	"log/slog"
	"sync"

	"github.com/ai-dashboad/ai-panel/backend/pkg/keypool"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"github.com/ai-dashboad/ai-panel/backend/pkg/redisx"
)

// Backend names reported by Status.
const (
	BackendMemory = "memory"
	BackendRedis  = "redis"
)

// Mode summarises how state is currently shared.
const (
	ModeSingleNode = "single-node" // no Redis configured
	ModeShared     = "shared"      // Redis configured and reachable
	ModeDegraded   = "degraded"    // Redis configured but unreachable: node-local fallback in use
)

// Status is the admin-facing view (no secrets).
type Status struct {
	LimiterBackend string `json:"limiterBackend"` // configured backend: memory | redis
	KeyPoolBackend string `json:"keyPoolBackend"`
	Mode           string `json:"mode"` // single-node | shared | degraded
	// Redis is nil when AI_PANEL_REDIS_URL is not set.
	Redis *redisx.Status `json:"redis,omitempty"`
}

// Runtime is what Install built; Close stops its background work.
type Runtime struct {
	Client  *redisx.Client
	Limiter *ratelimit.Redis
	Store   *keypool.RedisStore
}

// Close stops the heartbeat and the health monitor and closes the Redis connections.
func (r *Runtime) Close() {
	if r == nil {
		return
	}
	r.Limiter.Close()
	_ = r.Client.Close()
}

var (
	mu  sync.RWMutex
	cur *redisx.Client
)

// InstallFromEnv wires the Redis-backed limiter and key-pool store when AI_PANEL_REDIS_URL is set.
// It returns (nil, nil) when it is not: nothing is changed and the in-memory defaults stay in use.
// An unreachable Redis is NOT an error (the gateway starts and degrades per AI_PANEL_REDIS_FAILMODE);
// an unparsable URL is.
func InstallFromEnv() (*Runtime, error) {
	c, err := redisx.FromEnv()
	if err != nil || c == nil {
		return nil, err
	}
	return Install(c), nil
}

// Install switches the process-wide limiter (ratelimit.Active) and the default key-pool Store to Redis.
func Install(c *redisx.Client) *Runtime {
	lim := ratelimit.NewRedis(ratelimit.RedisOptions{Client: c})
	st := keypool.NewRedisStore(c, nil)
	ratelimit.SetBackend(lim)
	keypool.SetDefaultStore(st)
	mu.Lock()
	cur = c
	mu.Unlock()

	cfg := c.Config()
	ctx, cancel := context.WithTimeout(context.Background(), 2*cfg.Timeout)
	err := c.Ping(ctx)
	cancel()
	rs := c.Status()
	if err != nil {
		slog.Warn("redis configured but not reachable at start-up; running on node-local fallback until it is",
			"event", "cluster_install", "address", rs.Address, "fail_mode", string(cfg.FailMode), "err", err.Error())
	} else {
		slog.Info("limiter and key-pool state are shared through Redis", "event", "cluster_install",
			"address", rs.Address, "tls", rs.TLS, "prefix", cfg.Prefix, "fail_mode", string(cfg.FailMode))
	}
	c.StartMonitor()
	return &Runtime{Client: c, Limiter: lim, Store: st}
}

// Uninstall restores the in-memory defaults (tests).
func Uninstall() {
	ratelimit.SetBackend(nil)
	keypool.SetDefaultStore(nil)
	mu.Lock()
	cur = nil
	mu.Unlock()
}

// Current reports which backend holds the state and whether Redis is reachable.
func Current() Status {
	mu.RLock()
	c := cur
	mu.RUnlock()
	if c == nil {
		return Status{LimiterBackend: BackendMemory, KeyPoolBackend: BackendMemory, Mode: ModeSingleNode}
	}
	rs := c.Status()
	mode := ModeShared
	if !rs.Connected {
		mode = ModeDegraded
	}
	return Status{LimiterBackend: BackendRedis, KeyPoolBackend: BackendRedis, Mode: mode, Redis: &rs}
}
