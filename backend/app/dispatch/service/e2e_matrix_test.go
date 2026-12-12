package service

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
)

var allProtos = []pproto{protoChat, protoAnthropic, protoResponses}

func assertBilledOnce(t *testing.T, e *env, mock *mockupstream.Server, wantProvider string) {
	t.Helper()
	logs := e.waitLogs(1)
	recs := e.records()
	if len(recs) != 1 {
		t.Fatalf("want exactly 1 billing record, got %d (logs=%+v)", len(recs), logs)
	}
	u := lastMock(t, mock).Usage
	r := recs[0]
	if r.ProviderCode != wantProvider {
		t.Fatalf("provider=%s want %s", r.ProviderCode, wantProvider)
	}
	if r.InputTokens != u.In+u.CacheRead+u.CacheWrite || r.OutputTokens != u.Out {
		t.Fatalf("billed tokens in=%d out=%d, upstream reported %+v", r.InputTokens, r.OutputTokens, u)
	}
	// cache tokens are billed at the model's cache price (env.model sets one)
	if want := expectedCost(u.In, u.Out, u.CacheRead, u.CacheWrite); !near(r.CostBasis, want) {
		t.Fatalf("cost basis=%v want %v", r.CostBasis, want)
	}
	if !logs[0].Success || logs[0].InputTokens != r.InputTokens || logs[0].OutputTokens != r.OutputTokens {
		t.Fatalf("request log mismatch: %+v vs billing %+v", logs[0], r)
	}
	if !near(100-e.balance(), r.Cost) {
		t.Fatalf("balance drop %v != charge %v", 100-e.balance(), r.Cost)
	}
}

// TestProtocolMatrix runs every client protocol against every upstream protocol,
// stream and non-stream, and checks the client-visible result plus billing.
func TestProtocolMatrix(t *testing.T) {
	for _, client := range allProtos {
		for _, up := range allProtos {
			for _, stream := range []bool{false, true} {
				name := fmt.Sprintf("%s_to_%s/stream=%v", client, up, stream)
				t.Run(name, func(t *testing.T) {
					e := newEnv(t)
					mock, ts := e.upstream(mockupstream.Config{})
					e.provider("px", ts.URL, up)
					e.model("m-matrix", "px")

					resp := e.do(clientPath(client), buildReq(client, "m-matrix", "SYS-PROMPT-42", "hello  matrix world", stream, false), clientHeaders(client))
					body := readBody(t, resp)
					if resp.StatusCode != 200 {
						t.Fatalf("status %d: %s", resp.StatusCode, body)
					}
					wantCT := "application/json"
					if stream {
						wantCT = "text/event-stream"
					}
					if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, wantCT) {
						t.Fatalf("content-type %q want %q", ct, wantCT)
					}
					got := parseClient(t, client, body, stream)
					if got.Text != mockupstream.EchoText("hello matrix world") {
						t.Fatalf("text=%q\nbody:\n%s", got.Text, body)
					}
					if got.Stop != stopEnd || !got.Done {
						t.Fatalf("stop=%q done=%v\n%s", got.Stop, got.Done, body)
					}
					u := lastMock(t, mock).Usage
					if got.Out != u.Out || got.In != u.In {
						t.Fatalf("client-visible usage in=%d out=%d, upstream %+v\n%s", got.In, got.Out, u, body)
					}
					// system prompt reached the upstream in its native place
					if !strings.Contains(string(lastMock(t, mock).Body), "SYS-PROMPT-42") {
						t.Fatalf("system prompt lost in upstream body: %s", lastMock(t, mock).Body)
					}
					assertBilledOnce(t, e, mock, "px")
				})
			}
		}
	}
}

// TestToolMatrix: tool call out, then tool result back in, for every pair.
func TestToolMatrix(t *testing.T) {
	for _, client := range allProtos {
		for _, up := range allProtos {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s_to_%s/stream=%v", client, up, stream), func(t *testing.T) {
					e := newEnv(t)
					mock, ts := e.upstream(mockupstream.Config{})
					e.provider("px", ts.URL, up)
					e.model("m-tools", "px")

					// turn 1: model asks for the tool
					resp := e.do(clientPath(client), buildReq(client, "m-tools", "", "please use tool for Paris", stream, true), clientHeaders(client))
					body := readBody(t, resp)
					if resp.StatusCode != 200 {
						t.Fatalf("status %d: %s", resp.StatusCode, body)
					}
					got := parseClient(t, client, body, stream)
					if got.Stop != stopTools || got.ToolName != "get_weather" || got.ToolID == "" || !got.Done {
						t.Fatalf("tool call not surfaced: %+v\n%s", got, body)
					}
					if got.ToolArgs != `{"echo":"please use tool for Paris"}` {
						t.Fatalf("tool args=%q", got.ToolArgs)
					}
					if lastMock(t, mock).Usage.Out == 0 || got.Out != lastMock(t, mock).Usage.Out {
						t.Fatalf("usage out=%d upstream=%+v", got.Out, lastMock(t, mock).Usage)
					}

					// turn 2: client sends the tool result back
					resp = e.do(clientPath(client), buildToolFollowUp(client, "m-tools", "please use tool for Paris", got.ToolID, got.ToolArgs, "sunny 21C", stream), clientHeaders(client))
					body = readBody(t, resp)
					if resp.StatusCode != 200 {
						t.Fatalf("turn2 status %d: %s", resp.StatusCode, body)
					}
					got2 := parseClient(t, client, body, stream)
					if got2.Text != "tool result: sunny 21C" || got2.Stop != stopEnd {
						t.Fatalf("turn2: %+v\n%s", got2, body)
					}
					e.waitLogs(2)
					if n := len(e.records()); n != 2 {
						t.Fatalf("want 2 billing records (one per request), got %d", n)
					}
				})
			}
		}
	}
}

func TestLengthStopMapping(t *testing.T) {
	for _, client := range allProtos {
		for _, up := range allProtos {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s_to_%s/stream=%v", client, up, stream), func(t *testing.T) {
					e := newEnv(t)
					_, ts := e.upstream(mockupstream.Config{})
					e.provider("px", ts.URL, up)
					e.model("m-len", "px")
					body := withMaxTokens(t, client, buildReq(client, "m-len", "", "a b c d e f", stream, false), 2)
					resp := e.do(clientPath(client), body, clientHeaders(client))
					out := readBody(t, resp)
					got := parseClient(t, client, out, stream)
					if got.Stop != stopLength || got.Text != "echo: a" {
						t.Fatalf("%+v\n%s", got, out)
					}
				})
			}
		}
	}
}

func TestCacheTokensBilling(t *testing.T) {
	for _, up := range allProtos {
		t.Run(string(up), func(t *testing.T) {
			e := newEnv(t)
			_, ts := e.upstream(mockupstream.Config{Usage: &mockupstream.Usage{In: 100, Out: 40, CacheRead: 1000, CacheWrite: 200}})
			e.provider("px", ts.URL, up)
			e.model("m-cache", "px")
			resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-cache", "", "hi", true, false), nil)
			readBody(t, resp)
			e.waitLogs(1)
			recs := e.records()
			if len(recs) != 1 {
				t.Fatalf("records=%d", len(recs))
			}
			r := recs[0]
			if r.OutputTokens != 40 {
				t.Fatalf("out=%d", r.OutputTokens)
			}
			switch up {
			case protoAnthropic:
				if r.InputTokens != 1300 || !near(r.CostBasis, expectedCost(100, 40, 1000, 200)) {
					t.Fatalf("anthropic cache billing: in=%d cost=%v", r.InputTokens, r.CostBasis)
				}
			default:
				// prompt_tokens = 1100 (in + cached); cache write is not representable
				if r.InputTokens != 1100 || !near(r.CostBasis, expectedCost(100, 40, 1000, 0)) {
					t.Fatalf("openai cache billing: in=%d cost=%v", r.InputTokens, r.CostBasis)
				}
			}
		})
	}
}

// TestStreamIsIncremental proves chunks are flushed as they arrive instead of buffered.
func TestStreamIsIncremental(t *testing.T) {
	for _, client := range allProtos {
		for _, up := range allProtos {
			t.Run(fmt.Sprintf("%s_to_%s", client, up), func(t *testing.T) {
				e := newEnv(t)
				_, ts := e.upstream(mockupstream.Config{ChunkDelay: 70 * time.Millisecond})
				e.provider("px", ts.URL, up)
				e.model("m-inc", "px")
				resp := e.do(clientPath(client), buildReq(client, "m-inc", "", "one two three four five six", true, false), clientHeaders(client))
				if resp.StatusCode != 200 {
					t.Fatalf("status %d", resp.StatusCode)
				}
				for k, v := range map[string]string{"Cache-Control": "no-cache", "X-Accel-Buffering": "no"} {
					if resp.Header.Get(k) != v {
						t.Fatalf("header %s=%q want %q", k, resp.Header.Get(k), v)
					}
				}
				first, total, body := firstLineTimes(t, resp)
				if total < 400*time.Millisecond {
					t.Fatalf("upstream should take >400ms, total=%s (mock delay not applied?)", total)
				}
				if first > total/2 {
					t.Fatalf("first line after %s of %s total: response was buffered", first, total)
				}
				if got := parseClient(t, client, body, true); got.Text != "echo: one two three four five six" || !got.Done {
					t.Fatalf("%+v", got)
				}
			})
		}
	}
}

func TestChatPassthroughUsageInjectionAndStripping(t *testing.T) {
	for _, wants := range []bool{false, true} {
		t.Run(fmt.Sprintf("clientWantsUsage=%v", wants), func(t *testing.T) {
			e := newEnv(t)
			mock, ts := e.upstream(mockupstream.Config{})
			e.provider("px", ts.URL, protoChat)
			e.model("m-chat", "px")
			body := `{"model":"m-chat","stream":true,"messages":[{"role":"user","content":"x y"}]}`
			if wants {
				body = `{"model":"m-chat","stream":true,"stream_options":{"include_usage":true},"messages":[{"role":"user","content":"x y"}]}`
			}
			resp := e.do("/v1/chat/completions", body, nil)
			out := readBody(t, resp)
			if !strings.Contains(string(lastMock(t, mock).Body), `"include_usage":true`) {
				t.Fatalf("gateway must inject include_usage upstream: %s", lastMock(t, mock).Body)
			}
			if has := strings.Contains(out, `"usage"`); has != wants {
				t.Fatalf("client usage chunk present=%v want %v\n%s", has, wants, out)
			}
			if !strings.HasSuffix(strings.TrimSpace(out), "data: [DONE]") {
				t.Fatalf("missing [DONE]:\n%s", out)
			}
			assertBilledOnce(t, e, mock, "px")
		})
	}
}

func TestUpstreamAuthHeaders(t *testing.T) {
	e := newEnv(t)
	mock, ts := e.upstream(mockupstream.Config{})
	e.provider("pa", ts.URL, protoAnthropic)
	e.model("m-auth", "pa")
	resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-auth", "", "hi", false, false), nil)
	readBody(t, resp)
	r := lastMock(t, mock)
	if r.Header.Get("x-api-key") != upKey || r.Header.Get("anthropic-version") == "" || r.Header.Get("Authorization") != "" {
		t.Fatalf("anthropic upstream headers wrong: %v", r.Header)
	}
	if strings.Contains(r.Header.Get("x-api-key"), panelKey) {
		t.Fatal("panel key leaked upstream")
	}
}
