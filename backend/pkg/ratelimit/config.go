package ratelimit

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Environment variables (all integers; 0 or negative = unlimited; unset = built-in default).
const (
	EnvDefaultRPM         = "AI_PANEL_DEFAULT_RPM"         // per API key, when the key has no own override
	EnvDefaultTPM         = "AI_PANEL_DEFAULT_TPM"         // per API key
	EnvDefaultConcurrency = "AI_PANEL_DEFAULT_CONCURRENCY" // per API key
	EnvUserRPM            = "AI_PANEL_USER_RPM"            // all keys of one user together
	EnvUserTPM            = "AI_PANEL_USER_TPM"
	EnvUserConcurrency    = "AI_PANEL_USER_CONCURRENCY"
)

// Built-in defaults: generous enough not to bother normal use, tight enough to stop a runaway client.
// Token throughput is unlimited by default because spend is already bounded by prepaid balance holds.
const (
	BuiltinKeyRPM          = 600
	BuiltinKeyTPM          = 0
	BuiltinKeyConcurrency  = 32
	BuiltinUserRPM         = 1200
	BuiltinUserTPM         = 0
	BuiltinUserConcurrency = 128
)

// Config holds the limits applied when a key has no override.
type Config struct {
	KeyDefault Limits // per API key
	User       Limits // per user, across all of the user's keys
}

// BuiltinConfig returns the documented defaults.
func BuiltinConfig() Config {
	return Config{
		KeyDefault: Limits{RPM: BuiltinKeyRPM, TPM: BuiltinKeyTPM, MaxConcurrent: BuiltinKeyConcurrency},
		User:       Limits{RPM: BuiltinUserRPM, TPM: BuiltinUserTPM, MaxConcurrent: BuiltinUserConcurrency},
	}
}

func envInt(name string, def int64) int64 {
	v, ok := os.LookupEnv(name)
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil || n < 0 {
		return def
	}
	return n
}

// ConfigFromEnv reads the AI_PANEL_* variables on top of the built-in defaults.
func ConfigFromEnv() Config {
	c := BuiltinConfig()
	c.KeyDefault.RPM = envInt(EnvDefaultRPM, c.KeyDefault.RPM)
	c.KeyDefault.TPM = envInt(EnvDefaultTPM, c.KeyDefault.TPM)
	c.KeyDefault.MaxConcurrent = envInt(EnvDefaultConcurrency, c.KeyDefault.MaxConcurrent)
	c.User.RPM = envInt(EnvUserRPM, c.User.RPM)
	c.User.TPM = envInt(EnvUserTPM, c.User.TPM)
	c.User.MaxConcurrent = envInt(EnvUserConcurrency, c.User.MaxConcurrent)
	return c
}

// KeyLimits resolves a key's effective limits: an override > 0 wins, otherwise the default applies.
func (c Config) KeyLimits(rpm, tpm, conc *int) Limits {
	l := c.KeyDefault
	if rpm != nil && *rpm > 0 {
		l.RPM = int64(*rpm)
	}
	if tpm != nil && *tpm > 0 {
		l.TPM = int64(*tpm)
	}
	if conc != nil && *conc > 0 {
		l.MaxConcurrent = int64(*conc)
	}
	return l
}

// Subject IDs.
func KeySubject(keyID string) string  { return "key:" + keyID }
func UserSubject(userID int64) string { return "user:" + strconv.FormatInt(userID, 10) }

var (
	defOnce sync.Once
	defLim  *Memory
	defCfg  Config
)

// Default is the process-wide limiter shared by the gateway and the key-management API.
func Default() *Memory {
	defOnce.Do(func() {
		defLim = NewMemory(MemoryOptions{})
		defCfg = ConfigFromEnv()
	})
	return defLim
}

var (
	backendMu sync.RWMutex
	backend   Limiter
)

// SetBackend installs the process-wide limiter returned by Active (e.g. the Redis limiter).
// Pass nil to go back to the in-memory Default(). Call before serving traffic.
func SetBackend(l Limiter) {
	backendMu.Lock()
	backend = l
	backendMu.Unlock()
}

// Active is the limiter the gateway and the key API should use: the installed backend, or the
// in-memory Default() when none was installed.
func Active() Limiter {
	backendMu.RLock()
	b := backend
	backendMu.RUnlock()
	if b != nil {
		return b
	}
	return Default()
}

// DefaultConfig is the env-derived config used with Default().
func DefaultConfig() Config {
	Default()
	return defCfg
}

// SetHeaders writes x-ratelimit-* headers (OpenAI naming) and, for Anthropic clients,
// anthropic-ratelimit-* as well. Dimensions that are unlimited are omitted.
func SetHeaders(h http.Header, info Info, anthropic bool) {
	if info.LimitRequests > 0 {
		h.Set("x-ratelimit-limit-requests", strconv.FormatInt(info.LimitRequests, 10))
		h.Set("x-ratelimit-remaining-requests", strconv.FormatInt(info.RemainingRequests, 10))
		h.Set("x-ratelimit-reset-requests", fmtReset(info.ResetRequests))
	}
	if info.LimitTokens > 0 {
		h.Set("x-ratelimit-limit-tokens", strconv.FormatInt(info.LimitTokens, 10))
		h.Set("x-ratelimit-remaining-tokens", strconv.FormatInt(info.RemainingTokens, 10))
		h.Set("x-ratelimit-reset-tokens", fmtReset(info.ResetTokens))
	}
	if info.LimitConcurrent > 0 {
		h.Set("x-ratelimit-limit-concurrent", strconv.FormatInt(info.LimitConcurrent, 10))
		h.Set("x-ratelimit-remaining-concurrent", strconv.FormatInt(max64(info.LimitConcurrent-info.InFlight, 0), 10))
	}
	if anthropic {
		now := time.Now()
		if info.LimitRequests > 0 {
			h.Set("anthropic-ratelimit-requests-limit", strconv.FormatInt(info.LimitRequests, 10))
			h.Set("anthropic-ratelimit-requests-remaining", strconv.FormatInt(info.RemainingRequests, 10))
			h.Set("anthropic-ratelimit-requests-reset", now.Add(info.ResetRequests).UTC().Format(time.RFC3339))
		}
		if info.LimitTokens > 0 {
			h.Set("anthropic-ratelimit-tokens-limit", strconv.FormatInt(info.LimitTokens, 10))
			h.Set("anthropic-ratelimit-tokens-remaining", strconv.FormatInt(info.RemainingTokens, 10))
			h.Set("anthropic-ratelimit-tokens-reset", now.Add(info.ResetTokens).UTC().Format(time.RFC3339))
		}
	}
}

func fmtReset(d time.Duration) string {
	if d <= 0 {
		return "0s"
	}
	return d.Round(time.Second).String()
}
