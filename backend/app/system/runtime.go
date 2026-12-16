package system

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"gorm.io/gorm"
)

const builtinDefaultMaxTokens = 4096

// RateLimitConfig returns key/user defaults: DB positive overrides, then env, then builtin.
func RateLimitConfig(db *gorm.DB) ratelimit.Config {
	c := ratelimit.ConfigFromEnv()
	if db == nil {
		return c
	}
	lim := Effective(db).Limits
	if lim.DefaultRPM > 0 {
		c.KeyDefault.RPM = int64(lim.DefaultRPM)
	}
	if lim.DefaultTPM > 0 {
		c.KeyDefault.TPM = int64(lim.DefaultTPM)
	}
	if lim.DefaultConcurrency > 0 {
		c.KeyDefault.MaxConcurrent = int64(lim.DefaultConcurrency)
	}
	if lim.UserRPM > 0 {
		c.User.RPM = int64(lim.UserRPM)
	}
	if lim.UserTPM > 0 {
		c.User.TPM = int64(lim.UserTPM)
	}
	if lim.UserConcurrency > 0 {
		c.User.MaxConcurrent = int64(lim.UserConcurrency)
	}
	return c
}

// DefaultMaxTokens is assumed output size when the client omits max_tokens.
func DefaultMaxTokens(db *gorm.DB) int64 {
	if db != nil {
		if n := Effective(db).Limits.DefaultMaxTokens; n > 0 {
			return int64(n)
		}
	}
	if v, err := strconv.ParseInt(strings.TrimSpace(os.Getenv("AI_PANEL_DEFAULT_MAX_TOKENS")), 10, 64); err == nil && v > 0 {
		return v
	}
	return builtinDefaultMaxTokens
}

// TrustedProxyHops returns X-Forwarded-For hop count (DB > env > 1).
func TrustedProxyHops(db *gorm.DB) int {
	if db != nil {
		if n := Effective(db).Runtime.TrustedProxyHops; n > 0 {
			return n
		}
	}
	return EnvIntHint("AI_PANEL_TRUSTED_PROXY_HOPS", 1)
}

// HoldMaxAge is the orphan prepaid-hold threshold.
func HoldMaxAge(db *gorm.DB) time.Duration {
	if db != nil {
		if sec := Effective(db).Runtime.HoldMaxAgeSec; sec > 0 {
			return time.Duration(sec) * time.Second
		}
	}
	return envDuration("AI_PANEL_HOLD_MAX_AGE", 10*time.Minute)
}

// HoldJanitorInterval is how often orphaned holds are swept.
func HoldJanitorInterval(db *gorm.DB) time.Duration {
	if db != nil {
		if sec := Effective(db).Runtime.HoldJanitorIntervalSec; sec > 0 {
			return time.Duration(sec) * time.Second
		}
	}
	return envDuration("AI_PANEL_HOLD_JANITOR_INTERVAL", time.Minute)
}

// HealthInterval returns the active upstream probe period.
// ok=false means the loop is disabled.
func HealthInterval(db *gorm.DB) (time.Duration, bool) {
	if db != nil {
		rt := Effective(db).Runtime
		if rt.HealthDisabled {
			return 0, false
		}
		if rt.HealthIntervalSec > 0 {
			return time.Duration(rt.HealthIntervalSec) * time.Second, true
		}
	}
	return healthIntervalFromEnv()
}

func healthIntervalFromEnv() (time.Duration, bool) {
	v := strings.TrimSpace(os.Getenv("AI_PANEL_HEALTH_INTERVAL"))
	switch strings.ToLower(v) {
	case "":
		return 60 * time.Second, true
	case "0", "off", "false", "disabled", "no":
		return 0, false
	}
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d, true
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * time.Second, true
	}
	return 60 * time.Second, true
}

func envDuration(name string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def
	}
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return def
}

// LimitsDefaultsHint is the env/builtin snapshot for the admin UI placeholders.
func LimitsDefaultsHint() LimitsSettings {
	c := ratelimit.ConfigFromEnv()
	return LimitsSettings{
		DefaultRPM:         int(c.KeyDefault.RPM),
		DefaultTPM:         int(c.KeyDefault.TPM),
		DefaultConcurrency: int(c.KeyDefault.MaxConcurrent),
		UserRPM:            int(c.User.RPM),
		UserTPM:            int(c.User.TPM),
		UserConcurrency:    int(c.User.MaxConcurrent),
		DefaultMaxTokens:   int(DefaultMaxTokens(nil)),
	}
}

// RuntimeDefaultsHint is the env/builtin snapshot for the admin UI placeholders.
func RuntimeDefaultsHint() map[string]interface{} {
	hiv, hok := healthIntervalFromEnv()
	healthSec := 0
	if hok {
		healthSec = int(hiv / time.Second)
	}
	return map[string]interface{}{
		"trustedProxyHops":       EnvIntHint("AI_PANEL_TRUSTED_PROXY_HOPS", 1),
		"holdMaxAgeSec":          int(envDuration("AI_PANEL_HOLD_MAX_AGE", 10*time.Minute) / time.Second),
		"holdJanitorIntervalSec": int(envDuration("AI_PANEL_HOLD_JANITOR_INTERVAL", time.Minute) / time.Second),
		"healthIntervalSec":      healthSec,
		"healthEnabled":          hok,
	}
}
