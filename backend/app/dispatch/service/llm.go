package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	billing "github.com/ai-dashboad/ai-panel/backend/app/billing/service"
	routing "github.com/ai-dashboad/ai-panel/backend/app/routing/service"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/modelcaps"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/eventbus"
	"github.com/ai-dashboad/ai-panel/backend/pkg/modelmap"
	"github.com/google/uuid"
)

const maxRequestBody = 32 << 20
const maxUpstreamBody = 64 << 20

// Timeouts bound upstream calls. There is deliberately no total timeout for streams.
type Timeouts struct {
	Header     time.Duration // stream: time to first response headers
	NonStream  time.Duration // non-stream: whole request incl. body
	StreamIdle time.Duration // stream: max silence between upstream bytes
}

func (t Timeouts) withDefaults() Timeouts {
	if t.Header <= 0 {
		t.Header = 60 * time.Second
	}
	if t.NonStream <= 0 {
		t.NonStream = 120 * time.Second
	}
	if t.StreamIdle <= 0 {
		t.StreamIdle = 120 * time.Second
	}
	return t
}

// outcome of one provider attempt.
type outcome int

const (
	outRetry outcome = iota // try the next candidate
	outDone                 // response fully handled (success or terminal error)
)

// llmCall carries the state of one client request across provider attempts.
type llmCall struct {
	s      *ChatService
	w      http.ResponseWriter
	r      *http.Request
	client pproto

	body       []byte
	modelID    string
	stream     bool
	wantsUsage bool // chat client asked for stream_options.include_usage
	creq       *cReq

	userID    int64
	keyID     string
	model     data.Model
	requestID string
	started   time.Time
	mode      string

	provider data.Provider
	status   int
	success  bool
	errMsg   string
	notes    []string
	usage    cUsage
	outBytes int
	settled  bool

	lim callLimits // rate-limit lease + prepaid hold (limits.go)
	kp  callKeys   // key-pool selection + model mapping (keys.go)
}

func (c *llmCall) fail(e *cErr) {
	c.status = e.Status
	c.errMsg = e.Message
	writeNativeError(c.w, c.client, e)
	c.publishCallIssue(e)
}

// publishCallIssue emits rate-limited support notifications for known call failures.
func (c *llmCall) publishCallIssue(e *cErr) {
	if c.userID <= 0 || e == nil {
		return
	}
	base := map[string]string{
		"model": c.modelID,
	}
	switch e.Code {
	case "insufficient_quota":
		eventbus.Publish(eventbus.Event{
			Name: eventbus.CallQuota, UserID: c.userID, Vars: base,
			DedupKey: fmt.Sprintf("call_quota:%d", c.userID), DedupWindow: time.Hour,
		})
	case "unsupported_feature":
		vars := map[string]string{"model": c.modelID, "feature": e.Message}
		eventbus.Publish(eventbus.Event{
			Name: eventbus.CallUnsupported, UserID: c.userID, Vars: vars,
			DedupKey: fmt.Sprintf("call_unsupported:%d:%s", c.userID, c.modelID), DedupWindow: 6 * time.Hour,
		})
	case "context_overflow":
		eventbus.Publish(eventbus.Event{
			Name: eventbus.CallContext, UserID: c.userID, Vars: base,
			DedupKey: fmt.Sprintf("call_context:%d", c.userID), DedupWindow: 6 * time.Hour,
		})
	}
}

// publishUpstreamBurst notifies when the same user sees multiple upstream failures shortly.
func (c *llmCall) publishUpstreamBurst(e *cErr) {
	if c.userID <= 0 || e == nil {
		return
	}
	if e.Status < 400 || e.Status == 401 || e.Status == 402 || e.Status == 403 {
		return
	}
	var prior int64
	c.s.DB.Model(&data.RequestLog{}).
		Where("user_id = ? AND success = ? AND status_code >= ? AND created_at > ?",
			c.userID, false, 400, time.Now().Add(-10*time.Minute)).
		Count(&prior)
	if prior < 1 { // this request's log may not be written yet; require at least one earlier failure
		return
	}
	eventbus.Publish(eventbus.Event{
		Name: eventbus.CallUpstream, UserID: c.userID,
		Vars: map[string]string{
			"model":  c.modelID,
			"detail": fmt.Sprintf("HTTP %d", e.Status),
		},
		DedupKey:    fmt.Sprintf("call_upstream:%d", c.userID),
		DedupWindow: 30 * time.Minute,
	})
}

func (c *llmCall) note(s string) { c.notes = append(c.notes, s) }

func (c *llmCall) logLine() string {
	parts := make([]string, 0, len(c.notes)+1)
	if c.errMsg != "" {
		parts = append(parts, c.errMsg)
	}
	parts = append(parts, c.notes...)
	return truncate(strings.Join(parts, "; "), 500)
}

func (c *llmCall) writeLog() {
	_ = c.s.DB.Create(&data.RequestLog{
		RequestID: c.requestID, UserID: c.userID, APIKeyID: c.keyID, ModelID: c.modelID,
		ProviderCode: c.provider.ProviderCode, ProviderKeyID: c.kp.keyID(), UpstreamModel: c.kp.upModel,
		Mode: c.mode, StatusCode: c.status,
		Success: c.success, LatencyMs: time.Since(c.started).Milliseconds(),
		InputTokens: c.usage.Prompt(), OutputTokens: c.usage.Out, ErrorMessage: c.logLine(),
		CreatedAt: time.Now(),
	}).Error
}

// serveLLM is the shared entry for POST /v1/chat/completions, /v1/messages, /v1/responses.
func (s *ChatService) serveLLM(w http.ResponseWriter, r *http.Request, client pproto) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err != nil {
		writeNativeError(w, client, newErr(http.StatusRequestEntityTooLarge, "request body too large or unreadable"))
		return
	}
	raw, err := jsonMap(body)
	if err != nil {
		writeNativeError(w, client, newErr(http.StatusBadRequest, "request body must be valid JSON"))
		return
	}
	modelID := str(raw["model"])
	if modelID == "" {
		writeNativeError(w, client, newErr(http.StatusBadRequest, "model required"))
		return
	}
	if pub, hit := data.ResolveModelAlias(s.DB, modelID); hit {
		slog.Info("alias_hit", "event", "alias_hit", "from", modelID, "to", pub)
		modelID = pub
		raw["model"] = pub
		if b, err := json.Marshal(raw); err == nil {
			body = b
		}
	}
	userID, keyID, ok := s.authenticate(r)
	if !ok {
		writeNativeError(w, client, newErr(http.StatusUnauthorized, "valid API key required"))
		return
	}
	adm, ok := s.admit(w, r, client, userID, keyID, raw, body) // RPM/TPM/concurrency (limits.go)
	if !ok {
		return
	}
	defer adm.Close() // frees the slot on every exit path, panics and client disconnects included
	if err := billing.EnsureBalance(s.DB, userID); err != nil {
		e := newErr(http.StatusPaymentRequired, err.Error())
		if be, ok := err.(*bizerr.BizError); ok && be.Code == bizerr.APIKeyInvalid {
			e = newErr(http.StatusUnauthorized, be.Message)
		}
		writeNativeError(w, client, e)
		return
	}
	var model data.Model
	if err := s.DB.Where("model_id = ? AND deleted = ? AND enabled = ?", modelID, false, true).First(&model).Error; err != nil {
		e := newErr(http.StatusNotFound, "Model not found: "+modelID)
		e.Code = "model_not_found"
		writeNativeError(w, client, e)
		return
	}
	if !s.keyModelAllowed(keyID, modelID) { // per-key model allow-list
		e := newErr(http.StatusForbidden, "This API key is not allowed to use model: "+modelID)
		e.Code = "model_not_allowed"
		writeNativeError(w, client, e)
		return
	}
	candidates, mode := routing.ResolveProviderCandidates(s.DB, model)
	if len(candidates) == 0 {
		writeNativeError(w, client, newErr(http.StatusServiceUnavailable, "Provider unavailable"))
		return
	}

	c := &llmCall{
		s: s, w: w, r: r, client: client, body: body, modelID: modelID,
		userID: userID, keyID: keyID, model: model, requestID: uuid.NewString(),
		started: time.Now(), mode: mode, provider: candidates[0], status: http.StatusOK,
	}
	c.stream, _ = raw["stream"].(bool)
	c.wantsUsage, _ = obj(raw["stream_options"])["include_usage"].(bool)
	defer c.writeLog()
	c.lim.adm = adm
	defer c.releaseHold() // runs before writeLog; no-op once settled

	if c.modelHidden() { // a model mapping restricts this public model to other user groups
		e := newErr(http.StatusNotFound, "Model not found: "+modelID)
		e.Code = "model_not_found"
		c.fail(e)
		return
	}
	if !anyUpstreamKey(s.DB, candidates) {
		if client == protoChat && demoChatEnabled() {
			c.demoChat()
			return
		}
		c.fail(newErr(http.StatusServiceUnavailable, "No upstream key available — configure Providers API keys"))
		return
	}
	if !c.preflightCaps(raw) {
		return
	}
	if !c.placeHold(raw) { // prepaid hold of the worst-case cost (limits.go)
		return
	}
	c.run(candidates)
}

// preflightCaps runs capability gate + context policy against the primary provider's upstream.
func (c *llmCall) preflightCaps(raw map[string]any) bool {
	provider := c.provider.ProviderCode
	if provider == "" {
		provider = c.model.ProviderCode
	}
	up := c.upstreamModelFor(provider)
	cap, _ := modelcaps.Lookup(provider, up)
	var catalogFeats []string
	_ = json.Unmarshal([]byte(c.model.FeaturesJSON), &catalogFeats)
	needs := modelcaps.DetectNeeds(raw)
	if g := modelcaps.Gate(needs, cap, catalogFeats); !g.OK {
		slog.Warn("capability_rejected", "event", "capability_rejected",
			"feature", g.Feature, "provider", provider, "upstream_model", up, "request_id", c.requestID)
		e := newErr(http.StatusBadRequest, g.Message)
		e.Code = "unsupported_feature"
		c.fail(e)
		return false
	}
	policy := data.DictValue(c.s.DB, data.DictContextPolicy, data.DictItemContextMode)
	if policy == "" {
		policy = modelcaps.ContextPolicySoft
	}
	promptEst := int(holdPromptTokens(len(c.body)))
	if ok, remain := modelcaps.ContextCheck(policy, cap, promptEst); !ok {
		slog.Warn("context_rejected", "event", "context_rejected",
			"provider", provider, "upstream_model", up, "prompt_est", promptEst,
			"max_in", cap.MaxIn, "remain", remain, "request_id", c.requestID)
		e := newErr(http.StatusBadRequest, "prompt exceeds upstream context window")
		e.Code = "context_overflow"
		c.fail(e)
		return false
	}
	return true
}

// run walks the candidates. Failover is only possible while nothing has been
// written to the client (guaranteed by the attempt functions).
func (c *llmCall) run(candidates []data.Provider) {
	var last *cErr
	pool := c.s.pool()
	for _, p := range candidates {
		tried := map[int64]bool{} // pool keys of this provider already attempted by this request
		for n := 0; n < maxKeysPerProvider; n++ {
			sel, skip := pool.Pick(p, tried)
			if sel == nil {
				c.kp.skip = betterSkip(c.kp.skip, skipError(skip))
				break
			}
			if c.r.Context().Err() != nil {
				c.status = 499
				c.note("client disconnected before upstream answered")
				return
			}
			c.provider, c.kp.sel = p, sel
			c.resolveModel(p)
			out, e := c.attempt(p, sel.Secret)
			if out == outDone {
				c.reportDone()
				return
			}
			last = e
			c.noteFailure(p, e)
			c.noteKeyFailure(sel, e, pool.ReportFailure(sel, failureOf(e)))
			tried[sel.KeyID] = true
			if !sameProviderRetry(e) {
				break
			}
		}
	}
	e := c.kp.skip // nothing could be attempted: cooling down / over limit / no usable key
	if last != nil || e == nil {
		e = exhaustedError(last)
	}
	c.status = e.Status
	if c.errMsg == "" {
		c.errMsg = e.Message
	}
	writeNativeError(c.w, c.client, e)
	if last != nil {
		c.publishUpstreamBurst(last)
	}
}

func (c *llmCall) noteFailure(p data.Provider, e *cErr) {
	if e == nil {
		return
	}
	c.errMsg = fmt.Sprintf("%s: upstream status=%d %s", p.ProviderCode, e.Status, truncate(e.Message, 120))
}

// exhaustedError maps the last retryable failure to what the client may see.
// Upstream credentials errors never leak details.
func exhaustedError(last *cErr) *cErr {
	if last == nil {
		return newErr(http.StatusServiceUnavailable, "No upstream key available")
	}
	switch {
	case last.Status == 429:
		e := newErr(429, "upstream rate limit exceeded; retry later")
		e.RetryAfter = last.RetryAfter
		return e
	case last.Status == 401 || last.Status == 403:
		return newErr(http.StatusBadGateway, "upstream authentication failed")
	case last.Status == http.StatusGatewayTimeout || last.Status == http.StatusRequestTimeout:
		return newErr(http.StatusGatewayTimeout, "upstream timed out")
	case last.Status >= 500 && last.Status != 502 && last.Status != 504:
		return newErr(http.StatusBadGateway, fmt.Sprintf("upstream error (HTTP %d)", last.Status))
	default:
		return newErr(http.StatusBadGateway, "upstream unavailable")
	}
}

// classify decides whether an upstream HTTP status may be retried on another candidate.
func classify(status int) (retry bool) {
	switch {
	case status == 408, status == 429, status >= 500:
		return true
	case status == 401, status == 403: // this upstream key is bad; another candidate may work
		return true
	}
	return false // 400/404/422/... are the caller's problem: surface, do not retry
}

func (c *llmCall) ensureCReq() (*cReq, *cErr) {
	if c.creq != nil {
		return c.creq, nil
	}
	cr, err := parseClientReq(c.client, c.body)
	if err != nil {
		return nil, newErr(http.StatusBadRequest, "invalid request: "+err.Error())
	}
	c.creq = cr
	return cr, nil
}

// publicMaxOut is the sellable catalog ceiling (0 = unset).
func (c *llmCall) publicMaxOut() int {
	if c.model.MaxOutputTokens != nil && *c.model.MaxOutputTokens > 0 {
		return *c.model.MaxOutputTokens
	}
	return 0
}

// upstreamModelFor returns the mapped upstream id for provider, or the public model id.
func (c *llmCall) upstreamModelFor(providerCode string) string {
	if c.kp.upModel != "" {
		return c.kp.upModel
	}
	if c.s != nil && c.s.DB != nil {
		c.loadMappings()
		if up, ok := modelmap.Resolve(c.kp.rules, c.modelID, providerCode, c.kp.groups); ok {
			return up
		}
	}
	if c.modelID != "" {
		return c.modelID
	}
	return c.model.ModelID
}

// clampMaxTokens fits the client's output budget to catalog + upstream ceilings
// and remaining context. Claude Code-style clients often send Anthropic-sized
// max_tokens while a mapped free upstream rejects values above its hard limit.
func (c *llmCall) clampMaxTokens(cr *cReq, providerCode string) bool {
	if cr == nil || cr.MaxTokens <= 0 {
		return false
	}
	up := c.upstreamModelFor(providerCode)
	got, clamped := modelcaps.Fit(modelcaps.Budget{
		Requested:     cr.MaxTokens,
		CatalogMax:    c.publicMaxOut(),
		ProviderCode:  providerCode,
		UpstreamModel: up,
		PromptTokens:  int(holdPromptTokens(len(c.body))),
	})
	if !clamped {
		return false
	}
	slog.Info("max_tokens_fitted", "event", "max_tokens_fitted",
		"provider", providerCode, "upstream_model", up,
		"from", cr.MaxTokens, "to", got, "request_id", c.requestID)
	cr.MaxTokens = got
	return true
}

// rewriteMaxTokens sets max_tokens / max_output_tokens / max_completion_tokens in a
// same-protocol JSON body when we clamped the canonical request.
func rewriteMaxTokens(body []byte, maxTokens int, client pproto) ([]byte, error) {
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	switch client {
	case protoResponses:
		raw["max_output_tokens"] = maxTokens
	case protoChat:
		if _, ok := raw["max_completion_tokens"]; ok {
			raw["max_completion_tokens"] = maxTokens
			delete(raw, "max_tokens")
		} else {
			raw["max_tokens"] = maxTokens
		}
	default: // anthropic messages
		raw["max_tokens"] = maxTokens
	}
	return json.Marshal(raw)
}

// payloadFor builds the upstream request body.
func (c *llmCall) payloadFor(up pproto, providerCode string) ([]byte, *cErr) {
	cr, e := c.ensureCReq()
	if e != nil {
		return nil, e
	}
	clamped := c.clampMaxTokens(cr, providerCode)
	if up == c.client {
		body := c.body
		if stripped, err := c.stripPassthrough(body, providerCode); err != nil {
			return nil, newErr(http.StatusBadRequest, "invalid request: "+err.Error())
		} else if stripped != nil {
			body = stripped
		}
		if clamped {
			b, err := rewriteMaxTokens(body, cr.MaxTokens, c.client)
			if err != nil {
				return nil, newErr(http.StatusBadRequest, "invalid request: "+err.Error())
			}
			body = b
		}
		if up == protoChat && c.stream {
			out, _, err := injectIncludeUsage(body)
			if err != nil {
				return nil, newErr(http.StatusBadRequest, "invalid request: "+err.Error())
			}
			return out, nil
		}
		return body, nil
	}
	if cr.N > 1 && up != protoChat {
		return nil, newErr(http.StatusBadRequest, "n>1 is only supported for OpenAI chat upstreams; refuse silent single-candidate conversion")
	}
	return encodeUpstreamReq(up, cr, c.stream), nil
}

// stripPassthrough drops unsupported top-level fields on same-protocol bodies.
func (c *llmCall) stripPassthrough(body []byte, providerCode string) ([]byte, error) {
	raw, err := jsonMap(body)
	if err != nil {
		return nil, err
	}
	up := c.upstreamModelFor(providerCode)
	cap, _ := modelcaps.Lookup(providerCode, up)
	profile := ""
	switch c.client {
	case protoAnthropic:
		profile = "anthropic_messages"
	case protoResponses:
		profile = "openai_responses"
	default:
		profile = "openai_chat"
	}
	var allow []string
	if c.s != nil && c.s.DB != nil {
		allow = parseStringListJSON(data.DictValue(c.s.DB, data.DictParamProfile, profile))
	}
	out, dropped := modelcaps.Strip(raw, cap, allow)
	if len(dropped) == 0 {
		return nil, nil
	}
	slog.Info("params_stripped", "event", "params_stripped",
		"provider", providerCode, "upstream_model", up, "dropped", dropped, "request_id", c.requestID)
	return json.Marshal(out)
}

func parseStringListJSON(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func (c *llmCall) upstreamHeaders(req *http.Request, up pproto, key string) {
	req.Header.Set("Content-Type", "application/json")
	if c.stream {
		req.Header.Set("Accept", "text/event-stream")
	}
	if up == protoAnthropic {
		req.Header.Set("x-api-key", key)
		ver := "2023-06-01"
		if c.client == protoAnthropic {
			if v := c.r.Header.Get("anthropic-version"); v != "" {
				ver = v
			}
			if b := c.r.Header.Get("anthropic-beta"); b != "" {
				req.Header.Set("anthropic-beta", b)
			}
		}
		req.Header.Set("anthropic-version", ver)
		return
	}
	req.Header.Set("Authorization", "Bearer "+key)
}

// send performs the upstream call. The returned cancel must be called by the caller.
func (c *llmCall) send(p data.Provider, key string, up pproto, payload []byte) (*http.Response, context.CancelFunc, *cErr) {
	t := c.s.timeouts()
	var (
		ctx    context.Context
		cancel context.CancelFunc
	)
	var hdrFired atomic.Bool
	var hdrTimer *time.Timer
	if c.stream {
		ctx, cancel = context.WithCancel(c.r.Context())
		hdrTimer = time.AfterFunc(t.Header, func() { hdrFired.Store(true); cancel() })
	} else {
		ctx, cancel = context.WithTimeout(c.r.Context(), t.NonStream)
	}
	baseOverride := ""
	if c.kp.sel != nil {
		baseOverride = c.kp.sel.BaseURL
	}
	if baseOverride != "" {
		slog.Info("endpoint_override", "event", "endpoint_override",
			"provider", p.ProviderCode, "base_url", baseOverride, "request_id", c.requestID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL(p, up, baseOverride), bytes.NewReader(payload))
	if err != nil {
		cancel()
		return nil, nil, newErr(http.StatusBadGateway, "invalid upstream url")
	}
	c.upstreamHeaders(req, up, key)
	resp, err := c.s.HTTP.Do(req)
	if hdrTimer != nil {
		hdrTimer.Stop()
	}
	if err != nil {
		cancel()
		return nil, nil, netErr(err, hdrFired.Load(), key)
	}
	return resp, cancel, nil
}

func netErr(err error, hdrFired bool, key string) *cErr {
	msg := strings.ReplaceAll(err.Error(), key, "***")
	var ne net.Error
	if hdrFired || errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		return &cErr{Status: http.StatusGatewayTimeout, Kind: "api_error", Message: "upstream timeout: " + msg, Timeout: true}
	}
	return &cErr{Status: http.StatusBadGateway, Kind: "api_error", Message: "upstream network error: " + msg, Transport: true}
}

// attempt tries one provider.
func (c *llmCall) attempt(p data.Provider, key string) (outcome, *cErr) {
	up := upstreamFor(p, c.client)
	payload, e := c.payloadFor(up, p.ProviderCode)
	if e == nil {
		payload, e = c.mapPayload(payload) // model mapping: public -> upstream name
	}
	if e != nil {
		c.fail(e)
		return outDone, nil
	}
	resp, cancel, e := c.send(p, key, up, payload)
	if e != nil {
		if c.r.Context().Err() != nil {
			c.status = 499
			c.note("client disconnected")
			return outDone, nil
		}
		return outRetry, e
	}
	defer cancel()
	if resp.StatusCode >= 300 {
		return c.upstreamStatusError(resp, key)
	}
	if c.stream {
		return c.doStream(resp, cancel, p, up, key)
	}
	return c.doNonStream(resp, p, up, key)
}

// upstreamStatusError handles a non-2xx upstream answer.
func (c *llmCall) upstreamStatusError(resp *http.Response, key string) (outcome, *cErr) {
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	e := parseUpstreamError(resp.StatusCode, b, key)
	e.RetryAfter = parseRetryAfter(resp.Header.Get("Retry-After"))
	if classify(resp.StatusCode) {
		return outRetry, e
	}
	// terminal: surface the upstream error in the CLIENT's protocol
	c.fail(e)
	return outDone, nil
}

// ---------- non-stream ----------

func (c *llmCall) doNonStream(resp *http.Response, p data.Provider, up pproto, key string) (outcome, *cErr) {
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamBody))
	if err != nil {
		if c.r.Context().Err() != nil {
			c.status = 499
			c.note("client disconnected")
			return outDone, nil
		}
		return outRetry, netErr(err, false, key)
	}
	cr, perr := decodeUpstreamResp(up, b)
	if perr != nil {
		return outRetry, newErr(http.StatusBadGateway, perr.Error())
	}
	u := c.finalUsage(cr.Usage, len(cr.Text)+toolBytes(cr.Tools), true)
	c.settle(p, u)
	c.success, c.status = true, http.StatusOK
	if up == c.client {
		ct := resp.Header.Get("Content-Type")
		if ct == "" {
			ct = "application/json"
		}
		c.w.Header().Set("Content-Type", ct)
		c.w.WriteHeader(http.StatusOK)
		_, _ = c.w.Write(c.echo(b)) // echo the public model name when a mapping applied
		return outDone, nil
	}
	c.w.Header().Set("Content-Type", "application/json")
	c.w.WriteHeader(http.StatusOK)
	_, _ = c.w.Write(encodeClientResp(c.client, cr, c.modelID, shortID(c.requestID)))
	return outDone, nil
}

func toolBytes(ts []cToolCall) int {
	n := 0
	for _, t := range ts {
		n += len(t.Args) + len(t.Name)
	}
	return n
}

func shortID(requestID string) string { return strings.ReplaceAll(requestID, "-", "") }

// ---------- usage + billing ----------

// finalUsage fills gaps with a chars/4 estimate and flags it in the log.
//
// complete=false means the stream died early: Anthropic's message_start carries a
// placeholder output_tokens (1), so the reported figure is raised to the estimate
// of what was actually streamed.
func (c *llmCall) finalUsage(u cUsage, outChars int, complete bool) cUsage {
	est := false
	if !complete {
		if e := estimateTokens(outChars); e > u.Out {
			u.Out, est = e, true
		}
	}
	if u.Prompt() == 0 {
		u.In = estimateTokens(len(c.body))
		est = u.In > 0
	}
	if u.Out == 0 && outChars > 0 {
		u.Out = estimateTokens(outChars)
		est = true
	}
	if est {
		c.note("usage_estimated")
	}
	return u
}

// settle charges exactly once per client request.
func (c *llmCall) settle(p data.Provider, u cUsage) {
	if c.settled {
		return
	}
	c.settled = true
	c.usage = u
	c.lim.adm.reconcile(u.Prompt() + u.Out)                  // TPM: estimate -> actual
	bumpProviderKeyUsage(c.s.DB, c.kp.sel, u.Prompt()+u.Out) // the pool key that actually served the request
	if u.Prompt()+u.Out == 0 {
		return
	}
	in, cr, cw := u.In, u.CacheRead, u.CacheWrite
	// Cache tokens with no cache price are billed as ordinary input rather than free.
	if c.model.CacheReadPrice <= 0 {
		in, cr = in+cr, 0
	}
	if c.model.CacheWritePrice <= 0 {
		in, cw = in+cw, 0
	}
	cost := billing.EstimateCostDetailed(c.model, in, u.Out, cr, cw, time.Now())
	if cost <= 0 {
		cost = 0.000001
	}
	if err := c.chargeUsage(p, u, cost); err != nil { // settles the hold (limits.go)
		c.note("billing_failed: " + truncate(err.Error(), 100))
	}
}

// ---------- demo ----------

func (c *llmCall) demoChat() {
	inTok, outTok := int64(12), int64(24)
	cost := billing.EstimateCost(c.model, inTok, outTok)
	if cost <= 0 {
		cost = 0.0001
	}
	if err := billing.ChargeUsage(c.s.DB, c.userID, c.keyID, c.modelID, c.provider.ProviderCode, inTok, outTok, cost, c.requestID); err != nil {
		c.fail(newErr(http.StatusPaymentRequired, err.Error()))
		return
	}
	c.usage = cUsage{In: inTok, Out: outTok}
	c.success = true
	writeDemoChat(c.w, c.requestID, c.modelID, c.mode, c.provider.ProviderCode, cost)
}
