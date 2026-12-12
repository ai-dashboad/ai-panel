// Package redisx is the thin shared Redis layer behind the cluster-wide rate limiter and key pool.
//
// It owns: configuration from the environment, key prefixing, per-command timeouts, and a tiny
// circuit breaker + health state so callers can cheaply ask "is Redis usable right now?" and fall
// back to their in-memory implementation instead of stalling every request on a dead server.
package redisx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// Environment variables.
const (
	EnvURL      = "AI_PANEL_REDIS_URL"      // redis://[:password@]host:port/db or rediss://...; unset = in-memory (single node)
	EnvPrefix   = "AI_PANEL_REDIS_PREFIX"   // key prefix, default "aipanel:"
	EnvFailMode = "AI_PANEL_REDIS_FAILMODE" // open (default) | closed; only affects the rate limiter
	EnvTimeout  = "AI_PANEL_REDIS_TIMEOUT"  // per-command timeout (Go duration, default 300ms)
)

// DefaultPrefix is used when EnvPrefix is empty.
const DefaultPrefix = "aipanel:"

// FailMode is what the rate limiter does while Redis is unreachable.
type FailMode string

const (
	// FailOpen falls back to the node-local in-memory limiter (default).
	FailOpen FailMode = "open"
	// FailClosed rejects requests with 503 while Redis is unreachable.
	FailClosed FailMode = "closed"
)

// quietLogger drops go-redis' internal log lines (one per failed dial attempt would flood the log
// during an outage); redisx reports outages itself, once per transition.
type quietLogger struct{}

func (quietLogger) Printf(context.Context, string, ...interface{}) {}

var quietOnce sync.Once

// Config is the resolved Redis configuration.
type Config struct {
	URL      string
	Prefix   string
	FailMode FailMode
	// Timeout bounds every Redis command (dial, read and write).
	Timeout time.Duration
	// ProbeInterval is how often a down Redis is retried (circuit half-open) and how often the monitor pings.
	ProbeInterval time.Duration
}

// ConfigFromEnv reads the AI_PANEL_REDIS_* variables. ok is false when AI_PANEL_REDIS_URL is unset/blank.
func ConfigFromEnv() (cfg Config, ok bool) {
	cfg.URL = strings.TrimSpace(os.Getenv(EnvURL))
	if cfg.URL == "" {
		return Config{}, false
	}
	cfg.Prefix = os.Getenv(EnvPrefix)
	if cfg.Prefix == "" {
		cfg.Prefix = DefaultPrefix
	}
	cfg.FailMode = ParseFailMode(os.Getenv(EnvFailMode))
	if d, err := time.ParseDuration(strings.TrimSpace(os.Getenv(EnvTimeout))); err == nil && d > 0 {
		cfg.Timeout = d
	}
	return cfg, true
}

// ParseFailMode maps "closed" (any case) to FailClosed; everything else is FailOpen.
func ParseFailMode(s string) FailMode {
	if strings.EqualFold(strings.TrimSpace(s), "closed") {
		return FailClosed
	}
	return FailOpen
}

// Status is a secret-free snapshot for the admin API.
type Status struct {
	Address     string     `json:"address"` // host:port/db, never the password
	TLS         bool       `json:"tls"`
	Prefix      string     `json:"prefix"`
	FailMode    FailMode   `json:"failMode"`
	Connected   bool       `json:"connected"`
	LastError   string     `json:"lastError,omitempty"`
	LastOKAt    *time.Time `json:"lastOkAt,omitempty"`
	DownSince   *time.Time `json:"downSince,omitempty"`
	Transitions int64      `json:"transitions"` // up<->down flips since start
}

// Client wraps a go-redis client with prefixing, timeouts and health tracking.
type Client struct {
	rdb *redis.Client
	cfg Config
	now func() time.Time

	down      atomic.Bool
	nextProbe atomic.Int64 // unix nanos; while down, the next time one caller may try Redis
	flips     atomic.Int64

	mu        sync.Mutex
	lastErr   string
	lastOK    time.Time
	downSince time.Time
	warned    map[string]time.Time

	stopMon chan struct{}
	monOnce sync.Once
}

// FromEnv builds the client described by the environment. It returns (nil, nil) when
// AI_PANEL_REDIS_URL is unset, which means "use the in-memory implementations". It does not
// require Redis to be reachable: an unreachable server is handled by the fail mode at run time.
func FromEnv() (*Client, error) {
	cfg, ok := ConfigFromEnv()
	if !ok {
		return nil, nil
	}
	return New(cfg)
}

// New builds a client from cfg. It does not connect.
func New(cfg Config) (*Client, error) {
	quietOnce.Do(func() { redis.SetLogger(quietLogger{}) })
	opt, err := redis.ParseURL(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("%s is not a valid redis URL (want redis://[:password@]host:port/db or rediss://...): %s", EnvURL, redactErr(err, cfg.URL))
	}
	if cfg.Prefix == "" {
		cfg.Prefix = DefaultPrefix
	}
	if cfg.FailMode == "" {
		cfg.FailMode = FailOpen
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 300 * time.Millisecond
	}
	if cfg.ProbeInterval <= 0 {
		cfg.ProbeInterval = 2 * time.Second
	}
	opt.DialTimeout, opt.ReadTimeout, opt.WriteTimeout = cfg.Timeout, cfg.Timeout, cfg.Timeout
	opt.MaxRetries = 0 // the circuit breaker + fallback is our retry policy; do not stack latency
	opt.PoolTimeout = cfg.Timeout
	return &Client{rdb: redis.NewClient(opt), cfg: cfg, now: time.Now, warned: map[string]time.Time{}, stopMon: make(chan struct{})}, nil
}

// SetClock overrides the wall clock used by the circuit breaker (tests).
func (c *Client) SetClock(now func() time.Time) { c.now = now }

// R is the underlying go-redis client.
func (c *Client) R() *redis.Client { return c.rdb }

// Config returns the resolved configuration.
func (c *Client) Config() Config { return c.cfg }

// FailMode is the configured limiter failure policy.
func (c *Client) FailMode() FailMode { return c.cfg.FailMode }

// Key joins the configured prefix and parts.
func (c *Client) Key(parts ...string) string { return c.cfg.Prefix + strings.Join(parts, ":") }

// Ctx derives a context bounded by the per-command timeout. Use context.Background() as parent
// for cleanup work (Release/Reconcile) that must survive a cancelled request.
func (c *Client) Ctx(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(parent, c.cfg.Timeout)
}

// Available reports whether Redis should be tried now. While the circuit is open it returns
// false, except for one caller per ProbeInterval which gets true and acts as the probe.
func (c *Client) Available() bool {
	if !c.down.Load() {
		return true
	}
	now := c.now().UnixNano()
	next := c.nextProbe.Load()
	if now < next {
		return false
	}
	return c.nextProbe.CompareAndSwap(next, now+int64(c.cfg.ProbeInterval))
}

// Down reports the circuit state without consuming a probe.
func (c *Client) Down() bool { return c.down.Load() }

// IsConnErr says whether err means "Redis is unusable" (as opposed to a caller-side cancel, a
// missing key, or a script/logic error that says nothing about reachability).
func IsConnErr(err error) bool {
	if err == nil || errors.Is(err, redis.Nil) || errors.Is(err, context.Canceled) || errors.Is(err, redis.TxFailedErr) {
		return false
	}
	var re redis.Error
	if errors.As(err, &re) {
		// A reply from the server proves the server is up, except for states where it cannot serve us.
		m := re.Error()
		return strings.HasPrefix(m, "LOADING") || strings.HasPrefix(m, "READONLY") || strings.HasPrefix(m, "MASTERDOWN") || strings.HasPrefix(m, "CLUSTERDOWN")
	}
	return true
}

// Report feeds the circuit breaker with the outcome of one Redis call.
func (c *Client) Report(err error) {
	if err == nil || errors.Is(err, redis.Nil) {
		c.markUp()
		return
	}
	if !IsConnErr(err) {
		// Script/logic errors: the server answered. Do not trip the breaker, but do not hide them either.
		var re redis.Error
		if errors.As(err, &re) {
			c.markUp()
			c.Warn("redis-error", "redis returned an error: %v", err)
		}
		return
	}
	c.markDown(err)
}

func (c *Client) markUp() {
	c.mu.Lock()
	c.lastOK = c.now()
	was := c.down.Load()
	if was {
		c.down.Store(false)
		c.lastErr = ""
		c.downSince = time.Time{}
	}
	c.mu.Unlock()
	if was {
		c.flips.Add(1)
		slog.Info("redis recovered; cluster-wide rate limiting and key pool state are active again", "event", "redis_up")
	}
}

func (c *Client) markDown(err error) {
	msg := redactErr(err, c.cfg.URL)
	c.mu.Lock()
	c.lastErr = msg
	was := c.down.Load()
	if !was {
		c.down.Store(true)
		c.downSince = c.now()
	}
	c.mu.Unlock()
	c.nextProbe.Store(c.now().Add(c.cfg.ProbeInterval).UnixNano())
	if !was {
		c.flips.Add(1)
		slog.Warn("redis unavailable; falling back to node-local state (retrying in the background)",
			"event", "redis_down", "err", msg, "fail_mode", string(c.cfg.FailMode))
	}
}

// Warn logs at most one line per key every 30s (callers use it for per-request failure noise).
func (c *Client) Warn(key, format string, args ...any) {
	c.mu.Lock()
	t, ok := c.warned[key]
	now := c.now()
	if ok && now.Sub(t) < 30*time.Second {
		c.mu.Unlock()
		return
	}
	c.warned[key] = now
	c.mu.Unlock()
	slog.Warn(fmt.Sprintf(format, args...), "event", "redis_warn", "key", key)
}

// Ping checks reachability and feeds the breaker.
func (c *Client) Ping(ctx context.Context) error {
	ctx, cancel := c.Ctx(ctx)
	defer cancel()
	err := c.rdb.Ping(ctx).Err()
	c.Report(err)
	return err
}

// StartMonitor pings Redis every ProbeInterval so the health state (and admin status) stays
// fresh and recovery is detected without waiting for traffic. Stopped by Close.
func (c *Client) StartMonitor() {
	c.monOnce.Do(func() {
		go func() {
			t := time.NewTicker(c.cfg.ProbeInterval)
			defer t.Stop()
			for {
				select {
				case <-c.stopMon:
					return
				case <-t.C:
					_ = c.Ping(context.Background())
				}
			}
		}()
	})
}

// Close stops the monitor and closes the connection pool.
func (c *Client) Close() error {
	select {
	case <-c.stopMon:
	default:
		close(c.stopMon)
	}
	return c.rdb.Close()
}

// Status returns the current health snapshot.
func (c *Client) Status() Status {
	o := c.rdb.Options()
	addr, tls := o.Addr, o.TLSConfig != nil
	if u, err := url.Parse(c.cfg.URL); err == nil && u.Scheme == "rediss" {
		tls = true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	st := Status{Address: fmt.Sprintf("%s/%d", addr, o.DB), TLS: tls, Prefix: c.cfg.Prefix, FailMode: c.cfg.FailMode,
		Connected: !c.down.Load(), LastError: c.lastErr, Transitions: c.flips.Load()}
	if !c.lastOK.IsZero() {
		t := c.lastOK
		st.LastOKAt = &t
	}
	if !c.downSince.IsZero() {
		t := c.downSince
		st.DownSince = &t
	}
	return st
}

// redactErr removes the password (and the whole URL) from an error message.
func redactErr(err error, rawURL string) string {
	msg := err.Error()
	if u, perr := url.Parse(rawURL); perr == nil && u.User != nil {
		if pw, ok := u.User.Password(); ok && pw != "" {
			msg = strings.ReplaceAll(msg, pw, "***")
		}
	}
	return msg
}
