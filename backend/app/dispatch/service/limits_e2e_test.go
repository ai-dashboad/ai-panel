package service

// End-to-end tests (real handlers + sqlite + mock upstream) for rate limiting and prepaid holds.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	billing "github.com/ai-dashboad/ai-panel/backend/app/billing/service"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
)

const slowPrompt = "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen"

var fixedUsage = &mockupstream.Usage{In: 100, Out: 200} // cost 0.5 at the env.model prices

// limits installs a fresh limiter + config on the env's service.
func (e *env) limits(cfg ratelimit.Config) *ratelimit.Memory {
	lim := ratelimit.NewMemory(ratelimit.MemoryOptions{})
	e.svc.Limits = &LimitSettings{Limiter: lim, Config: &cfg}
	return lim
}

// setup registers one mock provider and one model; returns the mock.
func (e *env) setup(cfg mockupstream.Config) *mockupstream.Server {
	m, ts := e.upstream(cfg)
	e.provider("p1", ts.URL, protoChat)
	e.model("m1", "p1")
	return m
}

func (e *env) holds() []data.BalanceHold {
	var hs []data.BalanceHold
	e.db.Order("id asc").Find(&hs)
	return hs
}

func (e *env) available() (balance, held, avail float64) { return billing.HoldTotals(e.db, 1) }

func (e *env) waitFor(what string, cond func() bool) {
	e.t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			e.t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// openStream starts a streaming request and returns once the first SSE line arrived.
func (e *env) openStream(p pproto, body string) (*http.Response, *bufio.Reader, context.CancelFunc) {
	e.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "POST", e.gw.URL+clientPath(p), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range clientHeaders(p) {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		e.t.Fatal(err)
	}
	br := bufio.NewReader(resp.Body)
	if resp.StatusCode == 200 {
		if _, err := br.ReadString('\n'); err != nil {
			cancel()
			e.t.Fatalf("no first SSE line: %v", err)
		}
	}
	return resp, br, cancel
}

func drain(br *bufio.Reader) {
	for {
		if _, err := br.ReadString('\n'); err != nil {
			return
		}
	}
}

func slowCfg() mockupstream.Config {
	return mockupstream.Config{ChunkDelay: 80 * time.Millisecond, Usage: fixedUsage}
}

func slowBody(p pproto) string { return buildReq(p, "m1", "", slowPrompt, true, false) }

func (e *env) addKey(keyID, secret string, userID int64) {
	sum := sha256.Sum256([]byte(secret))
	e.db.Create(&data.APIKey{UserID: userID, KeyID: keyID, KeyHash: hex.EncodeToString(sum[:]), KeyPrefix: "sk-x", Name: keyID, Status: 1})
}

func errType(t *testing.T, p pproto, body string) (typ, code, msg string) {
	t.Helper()
	m, err := jsonMap([]byte(body))
	if err != nil {
		t.Fatalf("error body not JSON: %s", body)
	}
	if p == protoAnthropic {
		if str(m["type"]) != "error" {
			t.Fatalf("not an anthropic error envelope: %s", body)
		}
		return str(obj(m["error"])["type"]), "", str(obj(m["error"])["message"])
	}
	eo := obj(m["error"])
	return str(eo["type"]), str(eo["code"]), str(eo["message"])
}

// ---------------------------------------------------------------- rate limiting

func TestRateLimit429NativePerProtocol(t *testing.T) {
	for _, client := range allProtos {
		t.Run(string(client), func(t *testing.T) {
			e := newEnv(t)
			e.limits(ratelimit.Config{KeyDefault: ratelimit.Limits{RPM: 2}})
			mock := e.setup(mockupstream.Config{})
			for i := 0; i < 2; i++ {
				resp := e.do(clientPath(client), buildReq(client, "m1", "", "hi", false, false), clientHeaders(client))
				body := readBody(t, resp)
				if resp.StatusCode != 200 {
					t.Fatalf("req %d: %d %s", i, resp.StatusCode, body)
				}
				if got, want := resp.Header.Get("x-ratelimit-remaining-requests"), strconv.Itoa(1-i); got != want {
					t.Fatalf("remaining-requests = %q want %q", got, want)
				}
			}
			resp := e.do(clientPath(client), buildReq(client, "m1", "", "hi", false, false), clientHeaders(client))
			body := readBody(t, resp)
			if resp.StatusCode != 429 {
				t.Fatalf("status %d want 429: %s", resp.StatusCode, body)
			}
			if ra, err := strconv.Atoi(resp.Header.Get("Retry-After")); err != nil || ra < 1 || ra > 60 {
				t.Fatalf("Retry-After = %q", resp.Header.Get("Retry-After"))
			}
			for h, want := range map[string]string{"x-ratelimit-limit-requests": "2", "x-ratelimit-remaining-requests": "0"} {
				if resp.Header.Get(h) != want {
					t.Fatalf("%s = %q want %q", h, resp.Header.Get(h), want)
				}
			}
			if resp.Header.Get("x-ratelimit-reset-requests") == "" {
				t.Fatal("missing x-ratelimit-reset-requests")
			}
			typ, code, msg := errType(t, client, body)
			if typ != "rate_limit_error" || !strings.Contains(msg, "RPM") {
				t.Fatalf("type=%q msg=%q", typ, msg)
			}
			if client == protoAnthropic {
				if resp.Header.Get("anthropic-ratelimit-requests-limit") != "2" {
					t.Fatal("missing anthropic-ratelimit-requests-limit")
				}
			} else if code != "rate_limit_exceeded" {
				t.Fatalf("code = %q", code)
			}
			if n := len(mock.Requests()); n != 2 {
				t.Fatalf("rate-limited request reached the upstream (%d upstream calls)", n)
			}
			if n := len(e.holds()); n != 2 {
				t.Fatalf("rate-limited request must not place a hold: %d holds", n)
			}
		})
	}
}

func TestRateLimitPerKeyOverrideAndRefill(t *testing.T) {
	e := newEnv(t)
	e.limits(ratelimit.Config{KeyDefault: ratelimit.Limits{RPM: 100}})
	e.db.Model(&data.APIKey{}).Where("key_id = ?", "key1").Update("rate_limit_override", 1)
	e.setup(mockupstream.Config{})
	if r := e.do("/v1/chat/completions", buildReq(protoChat, "m1", "", "a", false, false), nil); r.StatusCode != 200 {
		t.Fatalf("first: %d", r.StatusCode)
	}
	if r := e.do("/v1/chat/completions", buildReq(protoChat, "m1", "", "a", false, false), nil); r.StatusCode != 429 {
		t.Fatalf("override RPM=1 not enforced: %d", r.StatusCode)
	}
	// raising the override takes effect immediately
	e.db.Model(&data.APIKey{}).Where("key_id = ?", "key1").Update("rate_limit_override", 5)
	if r := e.do("/v1/chat/completions", buildReq(protoChat, "m1", "", "a", false, false), nil); r.StatusCode != 200 {
		t.Fatalf("raised override ignored: %d", r.StatusCode)
	}
}

func TestRateLimitPerUserAcrossKeys(t *testing.T) {
	e := newEnv(t)
	e.limits(ratelimit.Config{User: ratelimit.Limits{RPM: 2}})
	e.addKey("key2", "sk-second", 1)
	e.setup(mockupstream.Config{})
	post := func(secret string) *http.Response {
		return e.do("/v1/chat/completions", buildReq(protoChat, "m1", "", "a", false, false), map[string]string{"Authorization": "Bearer " + secret})
	}
	if r := post(panelKey); r.StatusCode != 200 {
		t.Fatal(r.StatusCode)
	}
	if r := post("sk-second"); r.StatusCode != 200 {
		t.Fatal(r.StatusCode)
	}
	resp := post(panelKey)
	body := readBody(t, resp)
	if resp.StatusCode != 429 || !strings.Contains(body, "account") {
		t.Fatalf("user-level limit not shared across keys: %d %s", resp.StatusCode, body)
	}
}

func TestRateLimitedByOneUserDoesNotAffectAnother(t *testing.T) {
	e := newEnv(t)
	e.limits(ratelimit.Config{KeyDefault: ratelimit.Limits{RPM: 1}})
	e.addKey("keyB", "sk-userb", 2)
	e.db.Create(&data.BillingAccount{UserID: 2, Balance: 50, BillingRate: 1, Currency: "USD", UpdatedAt: time.Now()})
	e.setup(mockupstream.Config{})
	body := buildReq(protoChat, "m1", "", "a", false, false)
	e.do("/v1/chat/completions", body, nil)
	if r := e.do("/v1/chat/completions", body, nil); r.StatusCode != 429 {
		t.Fatal("user 1 should be limited")
	}
	if r := e.do("/v1/chat/completions", body, map[string]string{"Authorization": "Bearer sk-userb"}); r.StatusCode != 200 {
		t.Fatalf("noisy neighbour limited another user: %d", r.StatusCode)
	}
}

func TestTPMPrecheckAndReconcile(t *testing.T) {
	e := newEnv(t)
	lim := e.limits(ratelimit.Config{KeyDefault: ratelimit.Limits{TPM: 1000}})
	e.setup(mockupstream.Config{Usage: &mockupstream.Usage{In: 5, Out: 7}})
	req := func(maxTok int) string {
		return withMaxTokens(t, protoChat, buildReq(protoChat, "m1", "", "hello", false, false), maxTok)
	}
	// estimate ~ prompt + 900 fits; reconciled to the actual 12 tokens afterwards
	if r := e.do("/v1/chat/completions", req(900), nil); r.StatusCode != 200 {
		t.Fatalf("first: %d %s", r.StatusCode, readBody(t, r))
	}
	if u := lim.Usage("key:key1"); u.TPMUsed != 12 {
		t.Fatalf("TPM used after reconcile = %d, want actual usage 12", u.TPMUsed)
	}
	// a second 900-token request would not fit without the refund
	if r := e.do("/v1/chat/completions", req(900), nil); r.StatusCode != 200 {
		t.Fatalf("second: %d", r.StatusCode)
	}
	// a request bigger than the whole TPM can never pass
	resp := e.do("/v1/chat/completions", req(1500), nil)
	body := readBody(t, resp)
	_, _, msg := errType(t, protoChat, body)
	if resp.StatusCode != 429 || !strings.Contains(msg, "tokens-per-minute") || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	if resp.Header.Get("x-ratelimit-limit-tokens") != "1000" {
		t.Fatalf("missing token headers: %v", resp.Header)
	}
	if u := lim.Usage("key:key1"); u.TPMUsed != 24 {
		t.Fatalf("denied request leaked tokens: %d", u.TPMUsed)
	}
}

func TestTPMReservationBlocksParallelRequestThenRefunds(t *testing.T) {
	e := newEnv(t)
	e.limits(ratelimit.Config{KeyDefault: ratelimit.Limits{TPM: 1000}})
	e.setup(slowCfg())
	long := withMaxTokens(t, protoChat, slowBody(protoChat), 900)
	resp, br, cancel := e.openStream(protoChat, long)
	defer cancel()
	if resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	second := e.do("/v1/chat/completions", withMaxTokens(t, protoChat, buildReq(protoChat, "m1", "", "x", false, false), 900), nil)
	body := readBody(t, second)
	_, _, msg := errType(t, protoChat, body)
	if second.StatusCode != 429 || !strings.Contains(msg, "Rate limit reached for tokens") || second.Header.Get("Retry-After") == "" {
		t.Fatalf("in-flight reservation not enforced: %d %s", second.StatusCode, body)
	}
	drain(br)
	resp.Body.Close()
	e.waitFor("tpm refund", func() bool { return e.svc.limiter().Usage("key:key1").TPMUsed == 300 })
	// 300 actual tokens remain counted; a 600-token request fits only if the 900 reservation is gone
	if r := e.do("/v1/chat/completions", withMaxTokens(t, protoChat, buildReq(protoChat, "m1", "", "x", false, false), 600), nil); r.StatusCode != 200 {
		t.Fatalf("after settlement the reservation must be gone: %d", r.StatusCode)
	}
}

func TestConcurrencyCapWithParallelStreams(t *testing.T) {
	e := newEnv(t)
	lim := e.limits(ratelimit.Config{KeyDefault: ratelimit.Limits{MaxConcurrent: 2}})
	mock := e.setup(slowCfg())
	var brs []*bufio.Reader
	var bodies []interface{ Close() error }
	for i := 0; i < 2; i++ {
		resp, br, cancel := e.openStream(protoChat, slowBody(protoChat))
		defer cancel()
		if resp.StatusCode != 200 {
			t.Fatalf("stream %d: %d", i, resp.StatusCode)
		}
		brs, bodies = append(brs, br), append(bodies, resp.Body)
	}
	if u := lim.Usage("key:key1"); u.InFlight != 2 {
		t.Fatalf("in flight = %d", u.InFlight)
	}
	for _, client := range allProtos { // every protocol sees the cap, in its own shape
		resp := e.do(clientPath(client), buildReq(client, "m1", "", "x", false, false), clientHeaders(client))
		body := readBody(t, resp)
		typ, _, msg := errType(t, client, body)
		if resp.StatusCode != 429 || typ != "rate_limit_error" || !strings.Contains(msg, "concurrent") || resp.Header.Get("Retry-After") == "" {
			t.Fatalf("%s: %d %s", client, resp.StatusCode, body)
		}
		if resp.Header.Get("x-ratelimit-limit-concurrent") != "2" {
			t.Fatalf("%s: missing concurrency header", client)
		}
	}
	if n := len(mock.Requests()); n != 2 {
		t.Fatalf("upstream saw %d requests, want 2", n)
	}
	for i := range brs {
		drain(brs[i])
		bodies[i].Close()
	}
	e.waitFor("slots released", func() bool { return lim.Usage("key:key1").InFlight == 0 })
	if r := e.do("/v1/chat/completions", buildReq(protoChat, "m1", "", "x", false, false), nil); r.StatusCode != 200 {
		t.Fatalf("slot not reusable after streams ended: %d", r.StatusCode)
	}
	if st := lim.Stats(); st.DeniedConcurrency != 3 || st.InFlight != 0 {
		t.Fatalf("stats %+v", st)
	}
}

func TestSlotAndHoldReleasedOnClientDisconnect(t *testing.T) {
	e := newEnv(t)
	lim := e.limits(ratelimit.Config{KeyDefault: ratelimit.Limits{MaxConcurrent: 1}})
	e.setup(slowCfg())
	resp, br, cancel := e.openStream(protoChat, slowBody(protoChat))
	if _, held, _ := e.available(); held <= 0 {
		t.Fatal("hold must be visible while the stream runs")
	}
	if r := e.do("/v1/chat/completions", buildReq(protoChat, "m1", "", "x", false, false), nil); r.StatusCode != 429 {
		t.Fatalf("cap=1 not enforced: %d", r.StatusCode)
	}
	_, _ = br.ReadString('\n')
	cancel() // client walks away mid-stream
	resp.Body.Close()
	e.waitFor("slot release after disconnect", func() bool { return lim.Usage("key:key1").InFlight == 0 })
	e.waitFor("hold closed", func() bool { _, held, _ := e.available(); return held == 0 })
	if r := e.do("/v1/chat/completions", buildReq(protoChat, "m1", "", "x", false, false), nil); r.StatusCode != 200 {
		t.Fatalf("slot leaked after disconnect: %d", r.StatusCode)
	}
}

type panicRT struct{}

func (panicRT) RoundTrip(*http.Request) (*http.Response, error) { panic("boom in upstream client") }

func TestSlotAndHoldReleasedOnPanic(t *testing.T) {
	e := newEnv(t)
	lim := e.limits(ratelimit.Config{KeyDefault: ratelimit.Limits{MaxConcurrent: 1, TPM: 100000}})
	e.setup(mockupstream.Config{})
	e.svc.HTTP = &http.Client{Transport: panicRT{}}
	req, _ := http.NewRequest("POST", e.gw.URL+"/v1/chat/completions", strings.NewReader(buildReq(protoChat, "m1", "", "x", false, false)))
	req.Header.Set("Authorization", "Bearer "+panelKey)
	if resp, err := http.DefaultClient.Do(req); err == nil { // the server aborts the connection on panic
		resp.Body.Close()
	}
	e.waitFor("slot release after panic", func() bool { return lim.Usage("key:key1").InFlight == 0 })
	if u := lim.Usage("key:key1"); u.TPMUsed != 0 {
		t.Fatalf("TPM reservation not refunded after panic: %d", u.TPMUsed)
	}
	hs := e.holds()
	if len(hs) != 1 || hs[0].Status != data.HoldReleased {
		t.Fatalf("hold after panic: %+v", hs)
	}
	if !near(e.balance(), 100) {
		t.Fatalf("balance changed: %v", e.balance())
	}
}

// ---------------------------------------------------------------- prepaid holds

func TestHoldLifecycleSuccessAllProtocols(t *testing.T) {
	for _, client := range allProtos {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%v", client, stream), func(t *testing.T) {
				e := newEnv(t)
				e.limits(ratelimit.Config{})
				e.setup(mockupstream.Config{Usage: fixedUsage})
				body := withMaxTokens(t, client, buildReq(client, "m1", "", "hold me", stream, false), 500)
				resp := e.do(clientPath(client), body, clientHeaders(client))
				out := readBody(t, resp)
				if resp.StatusCode != 200 {
					t.Fatalf("%d %s", resp.StatusCode, out)
				}
				got := parseClient(t, client, out, stream)
				if !got.Done {
					t.Fatal("stream incomplete")
				}
				bal, held, avail := e.available()
				want := 100 - expectedCost(100, 200, 0, 0)
				if !near(bal, want) || held != 0 || !near(avail, want) {
					t.Fatalf("balance=%v held=%v avail=%v want balance %v", bal, held, avail, want)
				}
				hs := e.holds()
				if len(hs) != 1 || hs[0].Status != data.HoldSettled || !near(hs[0].Charged, expectedCost(100, 200, 0, 0)) || hs[0].Overage != 0 {
					t.Fatalf("hold rows %+v", hs)
				}
				if hs[0].Amount <= hs[0].Charged {
					t.Fatalf("hold %v must cover the actual charge %v", hs[0].Amount, hs[0].Charged)
				}
				rs := e.records()
				if len(rs) != 1 || rs[0].RequestID != hs[0].RequestID || !near(rs[0].Cost, hs[0].Charged) {
					t.Fatalf("records %+v", rs)
				}
				// idempotency: replaying the settlement and a late release charge/free nothing
				again, err := billing.SettleHold(e.db, billing.SettleInput{RequestID: hs[0].RequestID, ModelID: "m1", Cost: 0.5})
				if err != nil || again.Applied {
					t.Fatalf("replayed settle applied: %+v %v", again, err)
				}
				if ok, _ := billing.ReleaseHold(e.db, hs[0].RequestID); ok {
					t.Fatal("release of a settled hold reported success")
				}
				if !near(e.balance(), want) || len(e.records()) != 1 {
					t.Fatal("replay double-charged")
				}
			})
		}
	}
}

func TestHoldVisibleAndReducesAvailableWhileStreaming(t *testing.T) {
	e := newEnv(t)
	e.limits(ratelimit.Config{})
	e.setup(slowCfg())
	body := withMaxTokens(t, protoChat, slowBody(protoChat), 500)
	resp, br, cancel := e.openStream(protoChat, body)
	defer cancel()
	bal, held, avail := e.available()
	wantHold := billing.HoldAmount(e.db, data.Model{ModelID: "m1", InputPrice: 1, OutputPrice: 2, CacheReadPrice: 0.5, CacheWritePrice: 1.25},
		1, holdPromptTokens(len(body)), 500)
	if !near(bal, 100) || !near(held, wantHold) || !near(avail, 100-wantHold) {
		t.Fatalf("balance=%v held=%v avail=%v wantHold=%v", bal, held, avail, wantHold)
	}
	drain(br)
	resp.Body.Close()
	e.waitFor("hold settled", func() bool { _, h, _ := e.available(); return h == 0 })
}

func TestHoldSurvivesFailoverAndSettlesOnce(t *testing.T) {
	e := newEnv(t)
	e.limits(ratelimit.Config{})
	_, tsA := e.upstream(mockupstream.Config{DefaultMode: mockupstream.Mode500})
	mockB, tsB := e.upstream(mockupstream.Config{Usage: fixedUsage})
	e.provider("pa", tsA.URL, protoChat)
	e.provider("pb", tsB.URL, protoChat)
	e.model("m-fo", "pa")
	e.failover("pa", "pb")
	resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-fo", "", "failover", false, false), nil)
	if body := readBody(t, resp); resp.StatusCode != 200 {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	hs := e.holds()
	if len(hs) != 1 || hs[0].Status != data.HoldSettled {
		t.Fatalf("one hold per client request expected: %+v", hs)
	}
	if len(mockB.Requests()) != 1 || len(e.records()) != 1 || !near(e.balance(), 100-0.5) {
		t.Fatalf("billing after failover: records=%d balance=%v", len(e.records()), e.balance())
	}
}

func TestHoldReleasedWhenAllUpstreamsFail(t *testing.T) {
	for _, client := range allProtos {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%v", client, stream), func(t *testing.T) {
				e := newEnv(t)
				e.limits(ratelimit.Config{KeyDefault: ratelimit.Limits{MaxConcurrent: 1}})
				_, tsA := e.upstream(mockupstream.Config{DefaultMode: mockupstream.Mode500})
				_, tsB := e.upstream(mockupstream.Config{DefaultMode: mockupstream.Mode429})
				e.provider("pa", tsA.URL, protoChat)
				e.provider("pb", tsB.URL, protoChat)
				e.model("m-fail", "pa")
				e.failover("pa", "pb")
				resp := e.do(clientPath(client), buildReq(client, "m-fail", "", "doomed", stream, false), clientHeaders(client))
				if body := readBody(t, resp); resp.StatusCode < 400 {
					t.Fatalf("expected failure: %d %s", resp.StatusCode, body)
				}
				hs := e.holds()
				if len(hs) != 1 || hs[0].Status != data.HoldReleased || hs[0].Charged != 0 {
					t.Fatalf("hold must be released: %+v", hs)
				}
				if _, held, avail := e.available(); held != 0 || !near(avail, 100) || len(e.records()) != 0 {
					t.Fatalf("held=%v avail=%v records=%d", held, avail, len(e.records()))
				}
				if u := e.svc.limiter().Usage("key:key1"); u.InFlight != 0 || u.TPMUsed != 0 {
					t.Fatalf("limiter leaked: %+v", u)
				}
				if logs := e.waitLogs(1); !strings.Contains(logs[0].ErrorMessage, "hold_released") {
					t.Fatalf("release not logged: %q", logs[0].ErrorMessage)
				}
			})
		}
	}
}

func TestHoldSettlesConsumedTokensOnClientAbortMidStream(t *testing.T) {
	e := newEnv(t)
	e.limits(ratelimit.Config{})
	e.setup(mockupstream.Config{ChunkDelay: 80 * time.Millisecond}) // real (computed) usage, no override
	body := slowBody(protoChat)
	resp, br, cancel := e.openStream(protoChat, body)
	for i := 0; i < 6; i++ {
		_, _ = br.ReadString('\n')
	}
	cancel()
	resp.Body.Close()
	e.waitFor("settlement after abort", func() bool { hs := e.holds(); return len(hs) == 1 && hs[0].Status == data.HoldSettled })
	hs := e.holds()
	// usage is estimated from what was streamed (chars/4), so only bound it by the hold
	if hs[0].Charged <= 0 || hs[0].Charged > hs[0].Amount || hs[0].Overage != 0 {
		t.Fatalf("charged %v (hold %v, overage %v), want 0 < charged <= hold", hs[0].Charged, hs[0].Amount, hs[0].Overage)
	}
	rs := e.records()
	if len(rs) != 1 || !near(rs[0].Cost, hs[0].Charged) {
		t.Fatalf("records %+v", rs)
	}
	if _, held, _ := e.available(); held != 0 {
		t.Fatalf("held %v", held)
	}
	if logs := e.waitLogs(1); !strings.Contains(logs[0].ErrorMessage, "billed_consumed_tokens") {
		t.Fatalf("log %q", logs[0].ErrorMessage)
	}
}

func TestOverageIsCappedAtBalanceAndLedgered(t *testing.T) {
	e := newEnv(t)
	e.limits(ratelimit.Config{})
	// upstream reports far more usage than the hold anticipated (cost 3.0 vs. ~0.04 held)
	e.setup(mockupstream.Config{Usage: &mockupstream.Usage{In: 1000, Out: 1000}})
	e.db.Model(&data.BillingAccount{}).Where("user_id = 1").Update("balance", 0.05)
	body := withMaxTokens(t, protoChat, buildReq(protoChat, "m1", "", "x", false, false), 1)
	resp := e.do("/v1/chat/completions", body, nil)
	if out := readBody(t, resp); resp.StatusCode != 200 {
		t.Fatalf("%d %s", resp.StatusCode, out)
	}
	if b := e.balance(); b < 0 || b > 1e-9 {
		t.Fatalf("balance must be capped at zero, got %v", b)
	}
	hs := e.holds()
	if len(hs) != 1 || hs[0].Status != data.HoldSettled || !near(hs[0].Charged, 0.05) || !near(hs[0].Overage, 3.0-0.05) {
		t.Fatalf("hold row %+v", hs)
	}
	var led []data.QuotaLedger
	e.db.Where("kind = ?", "overage").Find(&led)
	if len(led) != 1 || !near(led[0].Amount, 3.0-0.05) || led[0].UserID != 1 {
		t.Fatalf("ledger %+v", led)
	}
	if rs := e.records(); len(rs) != 1 || !near(rs[0].Cost, 0.05) || !near(rs[0].CostBasis, 3.0) {
		t.Fatalf("records %+v", rs)
	}
	if logs := e.waitLogs(1); !strings.Contains(logs[0].ErrorMessage, "billing_overage") {
		t.Fatalf("overage not visible in the request log: %q", logs[0].ErrorMessage)
	}
	// a drained account is now rejected up front
	if r := e.do("/v1/chat/completions", body, nil); r.StatusCode != 402 {
		t.Fatalf("empty balance: %d", r.StatusCode)
	}
}

func TestInsufficientAvailableBalanceRejectsBeforeUpstream402(t *testing.T) {
	for _, client := range allProtos {
		t.Run(string(client), func(t *testing.T) {
			e := newEnv(t)
			e.limits(ratelimit.Config{})
			mock := e.setup(mockupstream.Config{})
			e.db.Model(&data.BillingAccount{}).Where("user_id = 1").Update("balance", 0.0001)
			body := withMaxTokens(t, client, buildReq(client, "m1", "", "x", false, false), 4000)
			resp := e.do(clientPath(client), body, clientHeaders(client))
			out := readBody(t, resp)
			typ, code, msg := errType(t, client, out)
			if resp.StatusCode != 402 || !strings.Contains(msg, "insufficient") {
				t.Fatalf("%d %s", resp.StatusCode, out)
			}
			if client == protoAnthropic {
				if typ != "billing_error" {
					t.Fatalf("type %q", typ)
				}
			} else if typ != "insufficient_quota" || code != "insufficient_quota" {
				t.Fatalf("type=%q code=%q", typ, code)
			}
			if len(mock.Requests()) != 0 || len(e.holds()) != 0 {
				t.Fatal("rejected request must not reach the upstream or leave a hold")
			}
			if u := e.svc.limiter().Usage("key:key1"); u.InFlight != 0 {
				t.Fatalf("slot leaked on 402: %+v", u)
			}
		})
	}
}

func TestConcurrentRequestsCannotOverdrawBalance(t *testing.T) {
	e := newEnv(t)
	e.limits(ratelimit.Config{})
	mock := e.setup(slowCfg())
	model := data.Model{ModelID: "m1", InputPrice: 1, OutputPrice: 2, CacheReadPrice: 0.5, CacheWritePrice: 1.25}
	body := withMaxTokens(t, protoChat, slowBody(protoChat), 1000)
	h := billing.HoldAmount(e.db, model, 1, holdPromptTokens(len(body)), 1000)
	e.db.Model(&data.BillingAccount{}).Where("user_id = 1").Update("balance", 3.5*h) // room for exactly 3 holds

	const n = 12
	var wg sync.WaitGroup
	start := make(chan struct{})
	var mu sync.Mutex
	codes := map[int]int{}
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			req, _ := http.NewRequest("POST", e.gw.URL+"/v1/chat/completions", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+panelKey)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			_, _ = readAll(resp)
			mu.Lock()
			codes[resp.StatusCode]++
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()
	if codes[200] != 3 || codes[402] != n-3 {
		t.Fatalf("status mix %v, want 3x200 and %dx402 (balance covers exactly 3 holds)", codes, n-3)
	}
	if got := len(mock.Requests()); got != 3 {
		t.Fatalf("upstream saw %d requests", got)
	}
	e.waitFor("all holds settled", func() bool { _, held, _ := e.available(); return held == 0 })
	if b := e.balance(); b < 0 || !near(b, 3.5*h-3*0.5) {
		t.Fatalf("final balance %v, want %v", b, 3.5*h-1.5)
	}
	if len(e.records()) != 3 {
		t.Fatalf("records %d", len(e.records()))
	}
}

func readAll(r *http.Response) ([]byte, error) {
	defer r.Body.Close()
	var sb strings.Builder
	_, err := bufio.NewReader(r.Body).WriteTo(&sb)
	return []byte(sb.String()), err
}

func TestJanitorFreesOrphanedHoldAndRestoresAvailable(t *testing.T) {
	e := newEnv(t)
	e.limits(ratelimit.Config{})
	e.setup(mockupstream.Config{Usage: fixedUsage})
	// a crashed process left a hold that swallows the balance
	e.db.Create(&data.BalanceHold{RequestID: "orphan", UserID: 1, Amount: 99.99, Status: data.HoldOpen, CreatedAt: time.Now().Add(-time.Hour)})
	body := withMaxTokens(t, protoChat, buildReq(protoChat, "m1", "", "x", false, false), 1000)
	if r := e.do("/v1/chat/completions", body, nil); r.StatusCode != 402 {
		t.Fatalf("orphan hold should block: %d", r.StatusCode)
	}
	n, err := billing.ExpireStaleHolds(e.db, 10*time.Minute)
	if err != nil || n != 1 {
		t.Fatalf("expired %d %v", n, err)
	}
	if r := e.do("/v1/chat/completions", body, nil); r.StatusCode != 200 {
		t.Fatalf("after janitor: %d", r.StatusCode)
	}
}

// ---------------------------------------------------------------- stats endpoint

func TestAdminSystemStats(t *testing.T) {
	e := newEnv(t)
	e.limits(ratelimit.Config{KeyDefault: ratelimit.Limits{RPM: 1}})
	e.setup(mockupstream.Config{})
	body := buildReq(protoChat, "m1", "", "x", false, false)
	e.do("/v1/chat/completions", body, nil)
	e.do("/v1/chat/completions", body, nil) // 429

	call := func(admin bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/v1/admin/system/stats", nil)
		if admin {
			ctx := context.WithValue(req.Context(), mw.CtxUserID, int64(1))
			ctx = context.WithValue(ctx, mw.CtxRole, "admin")
			req = req.WithContext(ctx)
		}
		rec := httptest.NewRecorder()
		e.svc.systemStats(rec, req)
		return rec
	}
	if rec := call(false); rec.Code != 401 {
		t.Fatalf("anonymous must be rejected: %d", rec.Code)
	}
	rec := call(true)
	m, err := jsonMap(rec.Body.Bytes())
	if err != nil || num(m["code"]) != 200 {
		t.Fatalf("%s", rec.Body.String())
	}
	d := obj(m["data"])
	rl, holds := obj(d["rateLimit"]), obj(d["holds"])
	if num(rl["admitted"]) != 1 || num(rl["deniedRpm"]) != 1 {
		t.Fatalf("rateLimit counters %v", rl)
	}
	if num(holds["placed"]) < 1 || num(holds["settled"]) < 1 {
		t.Fatalf("hold counters %v", holds)
	}
	if obj(d["config"])["scope"] == nil {
		t.Fatal("config missing")
	}
}

func TestBufferedProxyEndpointsAreRateLimitedToo(t *testing.T) {
	e := newEnv(t)
	e.limits(ratelimit.Config{KeyDefault: ratelimit.Limits{RPM: 1}})
	e.setup(mockupstream.Config{})
	body := `{"model":"m1","input":"x"}`
	first := e.do("/v1/embeddings", body, nil) // the mock has no embeddings route; only the limiter matters here
	readBody(t, first)
	if first.StatusCode == 429 {
		t.Fatal("first request must pass the limiter")
	}
	second := e.do("/v1/embeddings", body, nil)
	out := readBody(t, second)
	if second.StatusCode != 429 || second.Header.Get("Retry-After") == "" {
		t.Fatalf("buffered proxy bypasses the limiter: %d %s", second.StatusCode, out)
	}
	if u := e.svc.limiter().Usage("key:key1"); u.InFlight != 0 {
		t.Fatalf("slot leaked: %+v", u)
	}
}
