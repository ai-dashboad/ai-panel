package service

// Rate limiting (RPM / TPM / concurrency) and prepaid balance holds for the LLM endpoints.
// See docs/LIMITS_AND_BILLING.md.

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	billing "github.com/ai-dashboad/ai-panel/backend/app/billing/service"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/modelcaps"
	"github.com/ai-dashboad/ai-panel/backend/pkg/cluster"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

// EnvDefaultMaxTokens caps the assumed output size of requests that omit max_tokens.
const EnvDefaultMaxTokens = "AI_PANEL_DEFAULT_MAX_TOKENS"

const builtinDefaultMaxTokens = 4096

// LimitSettings overrides the process-wide limiter / config (tests, embedding). nil fields use env defaults.
type LimitSettings struct {
	Limiter ratelimit.Limiter
	Config  *ratelimit.Config
	// DefaultMaxTokens is assumed for requests without max_tokens (0 = env / 4096).
	DefaultMaxTokens int64
}

func (s *ChatService) limiter() ratelimit.Limiter {
	if s.Limits != nil && s.Limits.Limiter != nil {
		return s.Limits.Limiter
	}
	return ratelimit.Active() // Redis-backed when AI_PANEL_REDIS_URL is set (see pkg/cluster), else in-memory
}

func (s *ChatService) limitConfig() ratelimit.Config {
	if s.Limits != nil && s.Limits.Config != nil {
		return *s.Limits.Config
	}
	return ratelimit.DefaultConfig()
}

func (s *ChatService) defaultMaxTokens() int64 {
	if s.Limits != nil && s.Limits.DefaultMaxTokens > 0 {
		return s.Limits.DefaultMaxTokens
	}
	if v, err := strconv.ParseInt(strings.TrimSpace(os.Getenv(EnvDefaultMaxTokens)), 10, 64); err == nil && v > 0 {
		return v
	}
	return builtinDefaultMaxTokens
}

// requestedMaxTokens reads the client's output cap in any of the three protocols.
func requestedMaxTokens(raw map[string]any) (int64, bool) {
	for _, k := range []string{"max_tokens", "max_completion_tokens", "max_output_tokens"} {
		if n := asInt64(raw[k]); n > 0 {
			return n, true
		}
	}
	return 0, false
}

// ---------- admission (rate limit) ----------

type admission struct{ lease ratelimit.Lease }

// Close frees the concurrency slot and refunds the TPM reservation if settlement never ran.
// Safe on a nil receiver and idempotent; call via defer so panics and disconnects release too.
func (a *admission) Close() {
	if a == nil || a.lease == nil {
		return
	}
	a.lease.Reconcile(0) // no-op when settlement already reconciled
	a.lease.Release()
}

// reconcile swaps the TPM estimate for the real token count.
func (a *admission) reconcile(tokens int64) {
	if a != nil && a.lease != nil {
		a.lease.Reconcile(tokens)
	}
}

// admit enforces the limits right after API-key auth. On denial it has already answered the
// client (protocol-native 429 + Retry-After + x-ratelimit-*) and returns false.
func (s *ChatService) admit(w http.ResponseWriter, r *http.Request, client pproto, userID int64, keyID string, raw map[string]any, body []byte) (*admission, bool) {
	cfg := s.limitConfig()
	var k data.APIKey
	_ = s.DB.Select("rate_limit_override", "tpm_limit_override", "concurrency_override").
		Where("key_id = ? AND deleted = ?", keyID, false).First(&k).Error
	keyLim := cfg.KeyLimits(k.RateLimitOverride, k.TPMLimitOverride, k.ConcurrencyOverride)

	maxOut, ok := requestedMaxTokens(raw)
	if !ok {
		maxOut = s.defaultMaxTokens()
	}
	est := estimateTokens(len(body)) + maxOut
	lease, den := s.limiter().Acquire(r.Context(), []ratelimit.Subject{
		{ID: ratelimit.KeySubject(keyID), Limits: keyLim},
		{ID: ratelimit.UserSubject(userID), Limits: cfg.User},
	}, est)
	if den != nil {
		e := rateLimitError(den)
		slog.Warn("rate_limited", "event", "rate_limited", "reason", string(den.Reason), "subject", den.SubjectID,
			"limit", den.Limit, "used", den.Used, "needed", den.Needed, "retry_after_s", int(e.RetryAfter.Seconds()),
			"user_id", userID, "key_id", keyID, "protocol", string(client), "path", r.URL.Path)
		ratelimit.SetHeaders(w.Header(), den.Info, client == protoAnthropic)
		writeNativeError(w, client, e)
		return nil, false
	}
	ratelimit.SetHeaders(w.Header(), lease.Info(), client == protoAnthropic)
	return &admission{lease: lease}, true
}

func rateLimitError(d *ratelimit.Denial) *cErr {
	who := "this API key"
	if strings.HasPrefix(d.SubjectID, "user:") {
		who = "this account (all of its API keys)"
	}
	var msg string
	switch d.Reason {
	case ratelimit.ReasonUnavailable:
		// fail-closed (AI_PANEL_REDIS_FAILMODE=closed) while the shared limiter store is down: not the client's fault
		e := newErr(http.StatusServiceUnavailable, "Rate limiter temporarily unavailable. Retry shortly.")
		e.Code = "rate_limiter_unavailable"
		e.RetryAfter = d.RetryAfter
		if e.RetryAfter < time.Second {
			e.RetryAfter = time.Second
		}
		return e
	case ratelimit.ReasonConcurrency:
		msg = fmt.Sprintf("Too many concurrent requests for %s: limit is %d in flight. Retry shortly.", who, d.Limit)
	case ratelimit.ReasonTPM:
		if d.Permanent {
			msg = fmt.Sprintf("Request needs about %d tokens (prompt + max_tokens), more than the %d tokens-per-minute limit of %s. Lower max_tokens or shorten the prompt.", d.Needed, d.Limit, who)
		} else {
			msg = fmt.Sprintf("Rate limit reached for tokens: %d TPM limit for %s, %d used, request needs about %d. Retry after %ds.", d.Limit, who, d.Used, d.Needed, retrySecs(d.RetryAfter))
		}
	default:
		msg = fmt.Sprintf("Rate limit reached for requests: %d RPM limit for %s. Retry after %ds.", d.Limit, who, retrySecs(d.RetryAfter))
	}
	e := newErr(http.StatusTooManyRequests, msg)
	e.RetryAfter = d.RetryAfter
	if e.RetryAfter < time.Second {
		e.RetryAfter = time.Second
	}
	return e
}

func retrySecs(d time.Duration) int {
	n := int(d.Seconds() + 0.5)
	if n < 1 {
		n = 1
	}
	return n
}

// ---------- prepaid hold ----------

// callLimits is the per-request limiter/hold state embedded in llmCall.
type callLimits struct {
	adm        *admission
	holdPlaced bool
	holdClosed bool // settled or released
}

// holdPromptTokens is a deliberately conservative (bytes/3) prompt estimate for the hold.
func holdPromptTokens(bodyBytes int) int64 { return int64(bodyBytes/3 + 1) }

// placeHold reserves the worst-case charge before any upstream work. It answers the client
// with 402 insufficient_quota and returns false when the available balance cannot cover it.
func (c *llmCall) placeHold(raw map[string]any) bool {
	maxOut, ok := requestedMaxTokens(raw)
	if !ok {
		maxOut = c.s.defaultMaxTokens()
	}
	// Match payloadFor: fit catalog + upstream ceilings + remaining context for the
	// primary provider so oversized client budgets do not over-hold.
	provider := c.model.ProviderCode
	if c.provider.ProviderCode != "" {
		provider = c.provider.ProviderCode
	}
	promptEst := int(holdPromptTokens(len(c.body)))
	if got, clamped := modelcaps.Fit(modelcaps.Budget{
		Requested:     int(maxOut),
		CatalogMax:    c.publicMaxOut(),
		ProviderCode:  provider,
		UpstreamModel: c.upstreamModelFor(provider),
		PromptTokens:  promptEst,
	}); clamped {
		maxOut = int64(got)
	}
	amount := billing.HoldAmount(c.s.DB, c.model, c.userID, holdPromptTokens(len(c.body)), maxOut)
	_, err := billing.HoldBalance(c.s.DB, billing.HoldRequest{
		RequestID: c.requestID, UserID: c.userID, APIKeyID: c.keyID, ModelID: c.modelID, Amount: amount,
	})
	if err == nil {
		c.lim.holdPlaced = true
		return true
	}
	if billing.IsInsufficient(err) {
		slog.Warn("billing_hold_rejected", "event", "billing_hold_rejected", "user_id", c.userID, "key_id", c.keyID,
			"model", c.modelID, "amount", amount, "request_id", c.requestID)
		e := newErr(http.StatusPaymentRequired, err.Error())
		e.Code = "insufficient_quota"
		c.fail(e)
		return false
	}
	slog.Error("billing_hold_failed", "event", "billing_hold_failed", "err", err, "request_id", c.requestID)
	c.fail(newErr(http.StatusServiceUnavailable, "billing temporarily unavailable"))
	return false
}

// releaseHold returns the hold if nothing settled it (upstream failure, abort before first byte, panic).
func (c *llmCall) releaseHold() {
	if !c.lim.holdPlaced || c.lim.holdClosed {
		return
	}
	c.lim.holdClosed = true
	if released, err := billing.ReleaseHold(c.s.DB, c.requestID); err != nil {
		slog.Error("billing_hold_release_failed", "event", "billing_hold_release_failed", "err", err, "request_id", c.requestID)
	} else if released {
		c.note("hold_released")
	}
}

// chargeUsage settles the hold (or charges directly when no hold was placed).
func (c *llmCall) chargeUsage(p data.Provider, u cUsage, cost float64) error {
	if !c.lim.holdPlaced {
		return billing.ChargeUsage(c.s.DB, c.userID, c.keyID, c.modelID, p.ProviderCode, u.Prompt(), u.Out, cost, c.requestID)
	}
	res, err := billing.SettleHold(c.s.DB, billing.SettleInput{
		RequestID: c.requestID, APIKeyID: c.keyID, ModelID: c.modelID, Provider: p.ProviderCode,
		InputTokens: u.Prompt(), OutputTokens: u.Out, Cost: cost,
	})
	if err != nil {
		return err
	}
	c.lim.holdClosed = true
	if res.Overage > 0 {
		c.note(fmt.Sprintf("billing_overage: %.6f uncollected", res.Overage))
	}
	return nil
}

// ---------- admin stats ----------

var processStart = time.Now()

func (s *ChatService) registerLimitRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/system/stats", s.systemStats)
}

// systemStats exposes in-memory counters of the limiter and the hold ledger (admin only).
func (s *ChatService) systemStats(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	cfg := s.limitConfig()
	cl := cluster.Current()
	scope := "single process, in-memory; counters reset on restart"
	if cl.Redis != nil {
		scope = "limits and key-pool state shared via Redis; counters in rateLimit are this node's, since its start"
	}
	response.WriteOK(w, map[string]any{
		"startedAt":     processStart,
		"uptimeSeconds": int64(time.Since(processStart).Seconds()),
		"rateLimit":     s.limiter().Stats(),
		"holds":         billing.GetHoldStats(),
		// additive: which backend holds limiter / key-pool state and whether Redis is reachable
		"cluster": cl,
		"config": map[string]any{
			"keyDefault":       cfg.KeyDefault,
			"user":             cfg.User,
			"defaultMaxTokens": s.defaultMaxTokens(),
			"holdMaxAge":       billing.HoldMaxAgeFromEnv().String(),
			"scope":            scope,
		},
	})
}
