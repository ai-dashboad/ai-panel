package service

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/keypool"
	"github.com/ai-dashboad/ai-panel/backend/pkg/modelmap"
)

// maxKeysPerProvider bounds same-provider key failover inside one request.
const maxKeysPerProvider = 3

// pool returns the key pool bound to this service's database (shared with the admin API
// and the health loop through keypool.For).
func (s *ChatService) pool() *keypool.Pool { return keypool.For(s.DB) }

// callKeys is the per-request key-pool and model-mapping state of an llmCall.
type callKeys struct {
	sel     *keypool.Selection
	rules   []data.ModelMapping
	groups  []string
	loaded  bool
	upModel string // upstream model name when a mapping applies to the current attempt ("" = unmapped)
	skip    *cErr  // best "nothing to try" explanation when no attempt could be made
}

func (k *callKeys) keyID() int64 {
	if k.sel == nil {
		return 0
	}
	return k.sel.KeyID
}

// loadMappings reads the mapping table once per request.
func (c *llmCall) loadMappings() {
	if c.kp.loaded {
		return
	}
	c.kp.loaded = true
	c.kp.rules = modelmap.Load(c.s.DB)
	if len(c.kp.rules) > 0 {
		c.kp.groups = modelmap.UserGroups(c.s.DB, c.userID)
	}
}

// modelHidden is true when mappings restrict the public model to groups the caller is not in.
func (c *llmCall) modelHidden() bool {
	c.loadMappings()
	return modelmap.Hidden(c.kp.rules, c.modelID, c.kp.groups)
}

// resolveModel decides the upstream model for one provider attempt.
func (c *llmCall) resolveModel(p data.Provider) {
	c.loadMappings()
	c.kp.upModel = ""
	if up, ok := modelmap.Resolve(c.kp.rules, c.modelID, p.ProviderCode, c.kp.groups); ok {
		c.kp.upModel = up
	}
}

// mapPayload rewrites "model" in the upstream request when a mapping applies.
func (c *llmCall) mapPayload(payload []byte) ([]byte, *cErr) {
	if c.kp.upModel == "" {
		return payload, nil
	}
	out, err := modelmap.RewriteRequestModel(payload, c.kp.upModel)
	if err != nil {
		return nil, newErr(http.StatusBadRequest, "invalid request: "+err.Error())
	}
	return out, nil
}

// echo restores the public model name in an upstream payload (response body / SSE event data).
func (c *llmCall) echo(b []byte) []byte {
	if c.kp.upModel == "" {
		return b
	}
	return modelmap.EchoModel(b, c.kp.upModel, c.modelID)
}

func (c *llmCall) echoStr(s string) string {
	if c.kp.upModel == "" {
		return s
	}
	return string(modelmap.EchoModel([]byte(s), c.kp.upModel, c.modelID))
}

// failureOf turns an attempt error into a pool Failure.
func failureOf(e *cErr) keypool.Failure {
	f := keypool.Failure{Status: e.Status, RetryAfter: e.RetryAfter}
	switch {
	case e.Timeout:
		f.Class = keypool.ClassTimeout
	case e.Transport:
		f.Class = keypool.ClassNetwork
	default:
		f.Class = keypool.ClassifyStatus(e.Status, false)
	}
	return f
}

// sameProviderRetry says whether another key of the same provider is worth trying after e:
// key-specific problems (429, 401/403) and plain HTTP 5xx are; timeouts and connection errors
// point at the provider itself, so the request moves on to the next candidate immediately.
func sameProviderRetry(e *cErr) bool {
	if e == nil || e.Timeout || e.Transport {
		return false
	}
	return e.Status == 429 || e.Status == 401 || e.Status == 403 || e.Status == 408 || e.Status >= 500
}

// skipError explains why a provider could not be attempted at all.
func skipError(sk keypool.Skip) *cErr {
	switch sk.Reason {
	case keypool.SkipRateLimit, keypool.SkipQuota:
		e := newErr(http.StatusTooManyRequests, "upstream capacity exhausted; retry later")
		e.RetryAfter = sk.Wait
		return e
	case keypool.SkipCooldown, keypool.SkipProviderCooldown:
		e := newErr(http.StatusServiceUnavailable, "upstream temporarily unavailable; retry later")
		e.RetryAfter = sk.Wait
		return e
	case keypool.SkipInvalid:
		return newErr(http.StatusBadGateway, "upstream authentication failed")
	}
	return nil
}

// betterSkip keeps the explanation with the shortest wait.
func betterSkip(cur, cand *cErr) *cErr {
	if cand == nil {
		return cur
	}
	if cur == nil || (cand.RetryAfter > 0 && (cur.RetryAfter == 0 || cand.RetryAfter < cur.RetryAfter)) {
		return cand
	}
	return cur
}

// reportDone feeds the pool after an attempt that fully handled the response.
func (c *llmCall) reportDone() {
	sel := c.kp.sel
	if sel == nil || c.status == 499 {
		return
	}
	pool := c.s.pool()
	if !c.success && c.status == http.StatusOK && c.errMsg != "" {
		// the stream died after the first byte: nothing to fail over to, but the key/provider is unhealthy
		pool.ReportFailure(sel, keypool.Failure{Class: keypool.ClassServer, Status: http.StatusBadGateway})
		return
	}
	pool.ReportSuccess(sel)
}

// noteKeyFailure records the failover trail in the request log (ids and statuses only).
func (c *llmCall) noteKeyFailure(sel *keypool.Selection, e *cErr, cool time.Duration) {
	label := "legacy"
	if sel.KeyID != 0 {
		label = fmt.Sprintf("#%d", sel.KeyID)
	}
	msg := fmt.Sprintf("key %s status=%d", label, e.Status)
	if cool > 0 {
		msg += fmt.Sprintf(" cooldown=%ds", int(cool.Seconds()+0.5))
	}
	c.note(msg)
}

// filterVisibleModels drops models that mappings restrict to groups the caller is not part of.
// Callers without a valid Panel key are treated as having no groups.
func (s *ChatService) filterVisibleModels(r *http.Request, rows []data.Model) []data.Model {
	rules := modelmap.Load(s.DB)
	restricted := false
	for _, m := range rules {
		if strings.TrimSpace(m.GroupCodes) != "" {
			restricted = true
			break
		}
	}
	if !restricted {
		return rows
	}
	var groups []string
	if uid, _, ok := s.authenticate(r); ok {
		groups = modelmap.UserGroups(s.DB, uid)
	}
	out := rows[:0:0]
	for _, m := range rows {
		if !modelmap.Hidden(rules, m.ModelID, groups) {
			out = append(out, m)
		}
	}
	return out
}

// mapRequest applies model mappings to a generic-proxy request body.
func (s *ChatService) mapRequest(userID int64, modelID string, p data.Provider, body []byte) ([]byte, string) {
	if modelID == "" {
		return body, ""
	}
	rules := modelmap.Load(s.DB)
	if len(rules) == 0 {
		return body, ""
	}
	up, ok := modelmap.Resolve(rules, modelID, p.ProviderCode, modelmap.UserGroups(s.DB, userID))
	if !ok {
		return body, ""
	}
	out, err := modelmap.RewriteRequestModel(body, up)
	if err != nil {
		return body, ""
	}
	return out, up
}

// reportGeneric feeds the pool from a buffered generic-proxy response.
func (s *ChatService) reportGeneric(sel *keypool.Selection, resp *http.Response) {
	if sel == nil {
		return
	}
	switch st := resp.StatusCode; {
	case st < 300:
		s.pool().ReportSuccess(sel)
	case classify(st):
		s.pool().ReportFailure(sel, failureOf(&cErr{Status: st, RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After"))}))
	default:
		s.pool().ReportSuccess(sel) // caller error (400/404/422): the key itself worked
	}
}
