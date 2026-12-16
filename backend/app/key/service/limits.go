package service

import (
	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"gorm.io/gorm"
)

// addLimitInfo adds the effective limits and live usage of a key to its DTO (additive fields).
// Usage comes from the active limiter: per gateway process (resets on restart) in memory mode,
// cluster-wide when AI_PANEL_REDIS_URL is set.
func addLimitInfo(db *gorm.DB, out map[string]interface{}, row data.APIKey) {
	lim := system.RateLimitConfig(db).KeyLimits(row.RateLimitOverride, row.TPMLimitOverride, row.ConcurrencyOverride)
	use := ratelimit.Active().Usage(ratelimit.KeySubject(row.KeyID))
	out["effectiveLimits"] = map[string]interface{}{
		"rpm": lim.RPM, "tpm": lim.TPM, "maxConcurrency": lim.MaxConcurrent, // 0 = unlimited
		"rpmIsDefault":  row.RateLimitOverride == nil || *row.RateLimitOverride <= 0,
		"tpmIsDefault":  row.TPMLimitOverride == nil || *row.TPMLimitOverride <= 0,
		"concIsDefault": row.ConcurrencyOverride == nil || *row.ConcurrencyOverride <= 0,
	}
	out["usage"] = map[string]interface{}{
		"rpmUsed": use.RPMUsed, "tpmUsed": use.TPMUsed, "inFlight": use.InFlight,
	}
}
