package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
)

// failingUpstream is the "A" side of a failover pair.
type failingUpstream struct {
	name string
	make func(t *testing.T, e *env) (mock *mockupstream.Server, url string)
}

func modeUpstream(mode string, cfg mockupstream.Config) func(t *testing.T, e *env) (*mockupstream.Server, string) {
	return func(t *testing.T, e *env) (*mockupstream.Server, string) {
		cfg.DefaultMode = mode
		m, ts := e.upstream(cfg)
		return m, ts.URL
	}
}

var retryableFailures = []failingUpstream{
	{"429", modeUpstream(mockupstream.Mode429, mockupstream.Config{RetryAfter: "30"})},
	{"500", modeUpstream(mockupstream.Mode500, mockupstream.Config{})},
	{"401_bad_key", modeUpstream(mockupstream.Mode401, mockupstream.Config{})},
	{"connection_refused", func(t *testing.T, e *env) (*mockupstream.Server, string) {
		ts := httptest.NewServer(http.NotFoundHandler())
		url := ts.URL
		ts.Close()
		return mockupstream.New(mockupstream.Config{}), url
	}},
	{"200_then_hangup_before_first_event", func(t *testing.T, e *env) (*mockupstream.Server, string) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
		}))
		t.Cleanup(ts.Close)
		return mockupstream.New(mockupstream.Config{}), ts.URL
	}},
}

func TestFailoverBeforeFirstByte(t *testing.T) {
	for _, fail := range retryableFailures {
		for _, client := range allProtos {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/stream=%v", fail.name, client, stream), func(t *testing.T) {
					if fail.name == "200_then_hangup_before_first_event" && !stream {
						t.Skip("stream-only failure")
					}
					e := newEnv(t)
					_, urlA := fail.make(t, e)
					mockB, tsB := e.upstream(mockupstream.Config{})
					e.provider("pa", urlA, protoChat)
					e.provider("pb", tsB.URL, protoAnthropic) // fail over across protocols too
					e.model("m-fo", "pa")
					e.failover("pa", "pb")

					start := time.Now()
					resp := e.do(clientPath(client), buildReq(client, "m-fo", "", "failover please", stream, false), clientHeaders(client))
					body := readBody(t, resp)
					if resp.StatusCode != 200 {
						t.Fatalf("status %d: %s", resp.StatusCode, body)
					}
					if time.Since(start) > 3*time.Second {
						t.Fatal("Retry-After must be honoured by skipping the candidate, not by sleeping")
					}
					got := parseClient(t, client, body, stream)
					if got.Text != "echo: failover please" || !got.Done {
						t.Fatalf("%+v\n%s", got, body)
					}
					if n := len(mockB.Requests()); n != 1 {
						t.Fatalf("fallback provider got %d requests", n)
					}
					assertBilledOnce(t, e, mockB, "pb")
					if !strings.Contains(e.waitLogs(1)[0].ErrorMessage, "pa") {
						t.Fatalf("failover not noted in log: %q", e.waitLogs(1)[0].ErrorMessage)
					}
				})
			}
		}
	}
}

func upstreamStatusServer(t *testing.T, status int, hits *int) *httptest.Server {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"error":{"message":"upstream says no (%d) key=%s","type":"invalid_request_error"}}`, status, upKey)
	}))
	t.Cleanup(ts.Close)
	return ts
}

func TestNoRetryOnClientErrors(t *testing.T) {
	for _, status := range []int{400, 404, 422} {
		for _, client := range allProtos {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%d/%s/stream=%v", status, client, stream), func(t *testing.T) {
					e := newEnv(t)
					hitsA := 0
					tsA := upstreamStatusServer(t, status, &hitsA)
					mockB, tsB := e.upstream(mockupstream.Config{})
					e.provider("pa", tsA.URL, protoChat)
					e.provider("pb", tsB.URL, protoChat)
					e.model("m-400", "pa")
					e.failover("pa", "pb")

					resp := e.do(clientPath(client), buildReq(client, "m-400", "", "x", stream, false), clientHeaders(client))
					body := readBody(t, resp)
					if resp.StatusCode != status {
						t.Fatalf("status %d want %d: %s", resp.StatusCode, status, body)
					}
					if hitsA != 1 || len(mockB.Requests()) != 0 {
						t.Fatalf("must not retry: A=%d B=%d", hitsA, len(mockB.Requests()))
					}
					m, err := jsonMap([]byte(body))
					if err != nil {
						t.Fatalf("not JSON: %s", body)
					}
					if client == protoAnthropic {
						if str(m["type"]) != "error" || str(obj(m["error"])["type"]) == "" {
							t.Fatalf("not an anthropic error: %s", body)
						}
					} else if str(obj(m["error"])["message"]) == "" || str(obj(m["error"])["type"]) == "" {
						t.Fatalf("not an openai error: %s", body)
					}
					if !strings.Contains(body, "upstream says no") {
						t.Fatalf("upstream message should be mapped through: %s", body)
					}
					if strings.Contains(body, upKey) {
						t.Fatalf("upstream key leaked: %s", body)
					}
					logs := e.waitLogs(1)
					if len(e.records()) != 0 || logs[0].Success || logs[0].StatusCode != status {
						t.Fatalf("errors must not bill: records=%d log=%+v", len(e.records()), logs[0])
					}
				})
			}
		}
	}
}

func TestAllUpstreamsRateLimited(t *testing.T) {
	for _, client := range allProtos {
		t.Run(string(client), func(t *testing.T) {
			e := newEnv(t)
			_, ts := e.upstream(mockupstream.Config{DefaultMode: mockupstream.Mode429, RetryAfter: "17"})
			e.provider("pa", ts.URL, protoChat)
			e.model("m-rl", "pa")
			resp := e.do(clientPath(client), buildReq(client, "m-rl", "", "x", false, false), clientHeaders(client))
			body := readBody(t, resp)
			if resp.StatusCode != 429 || resp.Header.Get("Retry-After") != "17" {
				t.Fatalf("status=%d retry-after=%q body=%s", resp.StatusCode, resp.Header.Get("Retry-After"), body)
			}
			if len(e.records()) != 0 {
				t.Fatal("no billing on failure")
			}
		})
	}
}

func TestUpstreamCredentialFailureNeverLeaks(t *testing.T) {
	e := newEnv(t)
	_, ts := e.upstream(mockupstream.Config{DefaultMode: mockupstream.Mode401})
	e.provider("pa", ts.URL, protoChat)
	e.model("m-401", "pa")
	resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-401", "", "x", false, false), nil)
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("upstream 401 must not be shown as client 401 (client key is fine): %d %s", resp.StatusCode, body)
	}
	if strings.Contains(body, upKey) || strings.Contains(body, "mock:") {
		t.Fatalf("upstream detail leaked: %s", body)
	}
}

func TestMidStreamCutBillsConsumedAndDoesNotFailover(t *testing.T) {
	for _, client := range allProtos {
		for _, up := range allProtos {
			t.Run(fmt.Sprintf("%s_to_%s", client, up), func(t *testing.T) {
				e := newEnv(t)
				mockA, tsA := e.upstream(mockupstream.Config{DefaultMode: mockupstream.ModeCut, CutAfter: 2})
				mockB, tsB := e.upstream(mockupstream.Config{})
				e.provider("pa", tsA.URL, up)
				e.provider("pb", tsB.URL, protoChat)
				e.model("m-cut", "pa")
				e.failover("pa", "pb")

				resp := e.do(clientPath(client), buildReq(client, "m-cut", "", "a b c d e f", true, false), clientHeaders(client))
				body := readBody(t, resp)
				if resp.StatusCode != 200 {
					t.Fatalf("status %d", resp.StatusCode)
				}
				got := parseClient(t, client, body, true)
				if got.Text != "echo: a" || got.Done || got.Stop != "" {
					t.Fatalf("client must see the partial text and NO terminal marker: %+v\n%s", got, body)
				}
				if !strings.Contains(body, "upstream stream interrupted") {
					t.Fatalf("client should receive an in-band error:\n%s", body)
				}
				if len(mockB.Requests()) != 0 || len(mockA.Requests()) != 1 {
					t.Fatalf("no failover after first byte: A=%d B=%d", len(mockA.Requests()), len(mockB.Requests()))
				}
				logs := e.waitLogs(1)
				recs := e.records()
				if len(recs) != 1 {
					t.Fatalf("want 1 billing record, got %d", len(recs))
				}
				if want := estimateTokens(len("echo: a")); recs[0].OutputTokens != want || recs[0].InputTokens == 0 {
					t.Fatalf("consumed tokens should be estimated from streamed text: %+v want out=%d", recs[0], want)
				}
				lg := logs[0]
				if lg.Success || !strings.Contains(lg.ErrorMessage, "usage_estimated") || !strings.Contains(lg.ErrorMessage, "billed_consumed_tokens") {
					t.Fatalf("log must flag estimate+interrupt: %+v", lg)
				}
				if !near(100-e.balance(), recs[0].Cost) {
					t.Fatal("balance must drop by exactly one charge")
				}
			})
		}
	}
}

func TestClientDisconnectMidStreamBills(t *testing.T) {
	for _, client := range allProtos {
		for _, up := range []pproto{protoChat, protoAnthropic} {
			t.Run(fmt.Sprintf("%s_to_%s", client, up), func(t *testing.T) {
				e := newEnv(t)
				mock, ts := e.upstream(mockupstream.Config{ChunkDelay: 80 * time.Millisecond})
				e.provider("pa", ts.URL, up)
				e.model("m-dc", "pa")
				resp := e.do(clientPath(client), buildReq(client, "m-dc", "", "one two three four five six seven eight nine ten", true, false), clientHeaders(client))
				// read until we have seen some text, then hang up
				buf := make([]byte, 0, 4096)
				tmp := make([]byte, 512)
				deadline := time.Now().Add(3 * time.Second)
				for time.Now().Before(deadline) && !strings.Contains(string(buf), "two") {
					n, err := resp.Body.Read(tmp)
					buf = append(buf, tmp[:n]...)
					if err != nil {
						break
					}
				}
				resp.Body.Close()
				if !strings.Contains(string(buf), "two") {
					t.Fatalf("never saw streamed text: %s", buf)
				}
				logs := e.waitLogs(1)
				recs := e.records()
				if len(recs) != 1 || recs[0].OutputTokens == 0 {
					t.Fatalf("consumed tokens must be billed once: %+v", recs)
				}
				if logs[0].Success || !strings.Contains(logs[0].ErrorMessage, "client_disconnected_mid_stream") {
					t.Fatalf("log: %+v", logs[0])
				}
				// the cancel must propagate upstream (mock sees the hang-up)
				deadline = time.Now().Add(2 * time.Second)
				for time.Now().Before(deadline) {
					if rs := mock.Requests(); len(rs) == 1 && rs[0].Canceled {
						return
					}
					time.Sleep(20 * time.Millisecond)
				}
				t.Fatalf("client disconnect did not reach the upstream: %+v", mock.Requests())
			})
		}
	}
}

func TestTimeouts(t *testing.T) {
	t.Run("non-stream total timeout fails over", func(t *testing.T) {
		e := newEnv(t)
		e.svc.Timeouts.NonStream = 150 * time.Millisecond
		_, tsA := e.upstream(mockupstream.Config{DefaultMode: mockupstream.ModeSlow, SlowLatency: 800 * time.Millisecond})
		mockB, tsB := e.upstream(mockupstream.Config{})
		e.provider("pa", tsA.URL, protoChat)
		e.provider("pb", tsB.URL, protoChat)
		e.model("m-to", "pa")
		e.failover("pa", "pb")
		resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-to", "", "hi", false, false), nil)
		if body := readBody(t, resp); resp.StatusCode != 200 {
			t.Fatalf("%d %s", resp.StatusCode, body)
		}
		assertBilledOnce(t, e, mockB, "pb")
	})
	t.Run("stream header timeout fails over", func(t *testing.T) {
		e := newEnv(t)
		e.svc.Timeouts.Header = 150 * time.Millisecond
		_, tsA := e.upstream(mockupstream.Config{DefaultMode: mockupstream.ModeSlow, SlowLatency: 800 * time.Millisecond})
		mockB, tsB := e.upstream(mockupstream.Config{})
		e.provider("pa", tsA.URL, protoChat)
		e.provider("pb", tsB.URL, protoChat)
		e.model("m-to", "pa")
		e.failover("pa", "pb")
		resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-to", "", "hi", true, false), nil)
		if body := readBody(t, resp); resp.StatusCode != 200 || !strings.Contains(body, "[DONE]") {
			t.Fatalf("%d %s", resp.StatusCode, body)
		}
		assertBilledOnce(t, e, mockB, "pb")
	})
	t.Run("streams are not bound by the non-stream timeout", func(t *testing.T) {
		e := newEnv(t)
		e.svc.Timeouts.NonStream = 100 * time.Millisecond
		mock, ts := e.upstream(mockupstream.Config{ChunkDelay: 60 * time.Millisecond})
		e.provider("pa", ts.URL, protoChat)
		e.model("m-long", "pa")
		resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-long", "", "a b c d e f g h", true, false), nil)
		_, total, body := firstLineTimes(t, resp)
		if total < 400*time.Millisecond || !strings.Contains(body, "[DONE]") {
			t.Fatalf("long stream was cut: total=%s\n%s", total, body)
		}
		assertBilledOnce(t, e, mock, "pa")
	})
	t.Run("stream idle timeout aborts and bills consumed", func(t *testing.T) {
		e := newEnv(t)
		e.svc.Timeouts.StreamIdle = 150 * time.Millisecond
		_, ts := e.upstream(mockupstream.Config{ChunkDelay: 600 * time.Millisecond})
		e.provider("pa", ts.URL, protoChat)
		e.model("m-idle", "pa")
		resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-idle", "", "a b c", true, false), nil)
		body := readBody(t, resp)
		if strings.Contains(body, "[DONE]") || !strings.Contains(body, "upstream stream interrupted") {
			t.Fatalf("expected aborted stream:\n%s", body)
		}
		logs := e.waitLogs(1)
		if len(e.records()) != 1 || !strings.Contains(logs[0].ErrorMessage, "idle timeout") {
			t.Fatalf("records=%d log=%+v", len(e.records()), logs[0])
		}
	})
}

func TestNativeClientErrors(t *testing.T) {
	for _, client := range allProtos {
		t.Run(string(client), func(t *testing.T) {
			e := newEnv(t)
			_, ts := e.upstream(mockupstream.Config{})
			e.provider("pa", ts.URL, protoChat)
			e.model("m-ok", "pa")
			check := func(name string, resp *http.Response, status int) {
				t.Helper()
				body := readBody(t, resp)
				if resp.StatusCode != status {
					t.Fatalf("%s: status %d want %d: %s", name, resp.StatusCode, status, body)
				}
				m, _ := jsonMap([]byte(body))
				if client == protoAnthropic {
					if str(m["type"]) != "error" || obj(m["error"]) == nil {
						t.Fatalf("%s: not anthropic-native: %s", name, body)
					}
				} else if obj(m["error"]) == nil || str(obj(m["error"])["message"]) == "" {
					t.Fatalf("%s: not openai-native: %s", name, body)
				}
				if _, panelEnvelope := m["code"]; panelEnvelope {
					t.Fatalf("%s: panel envelope leaked into a protocol endpoint: %s", name, body)
				}
			}
			check("no key", e.do(clientPath(client), buildReq(client, "m-ok", "", "x", false, false), map[string]string{}), 401)
			check("bad key", e.do(clientPath(client), buildReq(client, "m-ok", "", "x", false, false), map[string]string{"Authorization": "Bearer nope", "x-api-key": "nope"}), 401)
			check("unknown model", e.do(clientPath(client), buildReq(client, "nope", "", "x", false, false), clientHeaders(client)), 404)
			check("bad json", e.do(clientPath(client), `{not json`, clientHeaders(client)), 400)
			check("missing model", e.do(clientPath(client), `{"messages":[]}`, clientHeaders(client)), 400)
			e.db.Exec("UPDATE t_billing_account SET balance = 0")
			check("no balance", e.do(clientPath(client), buildReq(client, "m-ok", "", "x", false, false), clientHeaders(client)), 402)
		})
	}
}

func TestNoUpstreamKeyIs503(t *testing.T) {
	e := newEnv(t)
	_, ts := e.upstream(mockupstream.Config{})
	p := e.provider("pa", ts.URL, protoChat)
	e.db.Model(&p).Update("api_key", "")
	e.model("m-nokey", "pa")
	resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-nokey", "", "x", false, false), nil)
	if body := readBody(t, resp); resp.StatusCode != 503 || !strings.Contains(body, `"error"`) {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
}

func TestSettleIsIdempotent(t *testing.T) {
	e := newEnv(t)
	p := e.provider("pa", "http://127.0.0.1:1", protoChat)
	m := e.model("m-once", "pa")
	c := &llmCall{s: e.svc, userID: 1, keyID: "key1", model: m, modelID: m.ModelID, requestID: "req-once"}
	c.settle(p, cUsage{In: 10, Out: 5})
	c.settle(p, cUsage{In: 10, Out: 5})
	if n := len(e.records()); n != 1 {
		t.Fatalf("double charge: %d records", n)
	}
}

func TestLongRunningPaths(t *testing.T) {
	for _, p := range []string{"/v1/chat/completions", "/v1/messages", "/v1/responses", "/api/v1/chat/completions"} {
		if !LongRunning(p) {
			t.Errorf("%s should be long running", p)
		}
	}
	if LongRunning("/api/v1/auth/login") {
		t.Error("login must keep the default deadline")
	}
}
