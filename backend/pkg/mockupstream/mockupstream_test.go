package mockupstream

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newSrv(t *testing.T, cfg Config) (*Server, *httptest.Server) {
	t.Helper()
	m := New(cfg)
	ts := httptest.NewServer(m)
	t.Cleanup(ts.Close)
	return m, ts
}

func post(t *testing.T, url, path, body string, hdr map[string]string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", url+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

var bearer = map[string]string{"Authorization": "Bearer k1"}
var anth = map[string]string{"x-api-key": "k1", "anthropic-version": "2023-06-01"}

func sseData(body string) []string {
	var out []string
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, "data: ") {
			out = append(out, strings.TrimPrefix(l, "data: "))
		}
	}
	return out
}

func TestChatNonStreamEcho(t *testing.T) {
	_, ts := newSrv(t, Config{APIKeys: []string{"k1"}})
	resp, body := post(t, ts.URL, "/v1/chat/completions", `{"model":"gpt-x","messages":[{"role":"user","content":"hello   world"}]}`, bearer)
	if resp.StatusCode != 200 {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	var out map[string]any
	_ = json.Unmarshal([]byte(body), &out)
	msg := out["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)
	if msg["content"] != EchoText("hello world") {
		t.Fatalf("content=%v", msg["content"])
	}
	u := out["usage"].(map[string]any)
	if u["prompt_tokens"].(float64) != 2 || u["completion_tokens"].(float64) != 3 {
		t.Fatalf("usage=%v", u)
	}
}

func TestChatStreamUsageOnlyWhenRequested(t *testing.T) {
	_, ts := newSrv(t, Config{})
	_, b1 := post(t, ts.URL, "/v1/chat/completions", `{"model":"m","stream":true,"messages":[{"role":"user","content":"a b"}]}`, bearer)
	d1 := sseData(b1)
	if d1[len(d1)-1] != "[DONE]" || strings.Contains(b1, `"usage"`) {
		t.Fatalf("no usage chunk expected:\n%s", b1)
	}
	_, b2 := post(t, ts.URL, "/v1/chat/completions", `{"model":"m","stream":true,"stream_options":{"include_usage":true},"messages":[{"role":"user","content":"a b"}]}`, bearer)
	d2 := sseData(b2)
	if len(d2) != len(d1)+1 || !strings.Contains(d2[len(d2)-2], `"choices":[]`) || !strings.Contains(d2[len(d2)-2], `"usage"`) {
		t.Fatalf("usage chunk expected before [DONE]:\n%s", b2)
	}
}

func TestChatToolCallStreaming(t *testing.T) {
	_, ts := newSrv(t, Config{})
	body := `{"model":"m","stream":true,"messages":[{"role":"user","content":"please use tool now"}],"tools":[{"type":"function","function":{"name":"get_weather","parameters":{}}}]}`
	_, b := post(t, ts.URL, "/v1/chat/completions", body, bearer)
	if !strings.Contains(b, `"name":"get_weather"`) || !strings.Contains(b, `"finish_reason":"tool_calls"`) {
		t.Fatalf("tool call stream wrong:\n%s", b)
	}
	args := ""
	for _, d := range sseData(b) {
		var c struct {
			Choices []struct {
				Delta struct {
					ToolCalls []struct {
						Function struct{ Arguments string }
					} `json:"tool_calls"`
				}
			}
		}
		if json.Unmarshal([]byte(d), &c) == nil && len(c.Choices) > 0 {
			for _, tc := range c.Choices[0].Delta.ToolCalls {
				args += tc.Function.Arguments
			}
		}
	}
	if args != `{"echo":"please use tool now"}` {
		t.Fatalf("args=%q", args)
	}
}

func TestAnthropicStreamEvents(t *testing.T) {
	_, ts := newSrv(t, Config{})
	_, b := post(t, ts.URL, "/v1/messages", `{"model":"m","max_tokens":50,"stream":true,"messages":[{"role":"user","content":"hi there"}]}`, anth)
	var events []string
	for _, l := range strings.Split(b, "\n") {
		if strings.HasPrefix(l, "event: ") {
			events = append(events, strings.TrimPrefix(l, "event: "))
		}
	}
	want := []string{"message_start", "content_block_start", "ping", "content_block_delta", "content_block_delta", "content_block_delta", "content_block_stop", "message_delta", "message_stop"}
	if strings.Join(events, ",") != strings.Join(want, ",") {
		t.Fatalf("events=%v", events)
	}
	if !strings.Contains(b, `"stop_reason":"end_turn"`) || !strings.Contains(b, `"output_tokens":3`) {
		t.Fatalf("body:\n%s", b)
	}
}

func TestAnthropicRequiresHeaders(t *testing.T) {
	_, ts := newSrv(t, Config{APIKeys: []string{"k1"}})
	body := `{"model":"m","max_tokens":5,"messages":[{"role":"user","content":"x"}]}`
	// bearer is not accepted on the Anthropic route
	resp, b := post(t, ts.URL, "/v1/messages", body, bearer)
	if resp.StatusCode != 401 || !strings.Contains(b, `"type":"error"`) {
		t.Fatalf("%d %s", resp.StatusCode, b)
	}
	resp, b = post(t, ts.URL, "/v1/messages", body, map[string]string{"x-api-key": "k1"})
	if resp.StatusCode != 400 || !strings.Contains(b, "anthropic-version") {
		t.Fatalf("%d %s", resp.StatusCode, b)
	}
	resp, _ = post(t, ts.URL, "/v1/messages", body, anth)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestAuthAllowListNativeShapes(t *testing.T) {
	_, ts := newSrv(t, Config{APIKeys: []string{"k1"}})
	resp, b := post(t, ts.URL, "/v1/chat/completions", `{"model":"m"}`, map[string]string{"Authorization": "Bearer nope"})
	if resp.StatusCode != 401 || !strings.Contains(b, `"error":{`) || !strings.Contains(b, "invalid_api_key") {
		t.Fatalf("openai 401: %d %s", resp.StatusCode, b)
	}
	resp, b = post(t, ts.URL, "/v1/responses", `{"model":"m"}`, nil)
	if resp.StatusCode != 401 {
		t.Fatalf("responses 401: %d %s", resp.StatusCode, b)
	}
	resp, b = post(t, ts.URL, "/v1/messages", `{"model":"m"}`, map[string]string{"x-api-key": "nope", "anthropic-version": "x"})
	if resp.StatusCode != 401 || !strings.HasPrefix(b, `{"error":{"message"`) && !strings.Contains(b, `"type":"error"`) {
		t.Fatalf("anthropic 401: %d %s", resp.StatusCode, b)
	}
}

func TestResponsesStreamAndNonStream(t *testing.T) {
	_, ts := newSrv(t, Config{})
	_, b := post(t, ts.URL, "/v1/responses", `{"model":"m","stream":true,"input":"one two"}`, bearer)
	for _, ev := range []string{"response.created", "response.output_text.delta", "response.completed"} {
		if !strings.Contains(b, "event: "+ev+"\n") {
			t.Fatalf("missing %s:\n%s", ev, b)
		}
	}
	_, b = post(t, ts.URL, "/v1/responses", `{"model":"m","input":"one two"}`, bearer)
	var out struct {
		Output []struct {
			Content []struct{ Text string }
		}
		Usage map[string]any
	}
	_ = json.Unmarshal([]byte(b), &out)
	if out.Output[0].Content[0].Text != EchoText("one two") || out.Usage["output_tokens"].(float64) != 3 {
		t.Fatalf("%s", b)
	}
}

func TestFailureInjection(t *testing.T) {
	_, ts := newSrv(t, Config{RetryAfter: "7"})
	body := func(model string) string {
		return `{"model":"` + model + `","messages":[{"role":"user","content":"x"}]}`
	}
	cases := map[string]int{"mock-429": 429, "mock-500": 500, "mock-400": 400, "mock-401": 401}
	for model, want := range cases {
		resp, b := post(t, ts.URL, "/v1/chat/completions", body(model), bearer)
		if resp.StatusCode != want || !strings.Contains(b, `"error"`) {
			t.Fatalf("%s: %d %s", model, resp.StatusCode, b)
		}
		if want == 429 && resp.Header.Get("Retry-After") != "7" {
			t.Fatalf("Retry-After=%q", resp.Header.Get("Retry-After"))
		}
	}
	// header wins over model name and works on the Anthropic route
	resp, b := post(t, ts.URL, "/v1/messages", `{"model":"claude","max_tokens":5,"messages":[{"role":"user","content":"x"}]}`,
		map[string]string{"x-api-key": "k", "anthropic-version": "1", "X-Mock-Mode": "mock-500"})
	if resp.StatusCode != 500 || !strings.Contains(b, `"type":"error"`) {
		t.Fatalf("%d %s", resp.StatusCode, b)
	}
}

func TestDefaultModeAndRecording(t *testing.T) {
	m, ts := newSrv(t, Config{DefaultMode: Mode500})
	resp, _ := post(t, ts.URL, "/v1/chat/completions", `{"model":"gpt","messages":[]}`, bearer)
	if resp.StatusCode != 500 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	reqs := m.Requests()
	if len(reqs) != 1 || reqs[0].Mode != Mode500 || reqs[0].Status != 500 || reqs[0].Model != "gpt" {
		t.Fatalf("%+v", reqs)
	}
	m.Reset()
	if len(m.Requests()) != 0 {
		t.Fatal("reset failed")
	}
}

func TestSlowEmptyAndUsageOverride(t *testing.T) {
	_, ts := newSrv(t, Config{SlowLatency: 120 * time.Millisecond})
	start := time.Now()
	post(t, ts.URL, "/v1/chat/completions", `{"model":"mock-slow","messages":[{"role":"user","content":"x"}]}`, bearer)
	if time.Since(start) < 100*time.Millisecond {
		t.Fatal("mock-slow answered too fast")
	}
	_, b := post(t, ts.URL, "/v1/chat/completions", `{"model":"mock-empty","messages":[{"role":"user","content":"x"}]}`, bearer)
	if !strings.Contains(b, `"content":""`) || !strings.Contains(b, `"completion_tokens":0`) {
		t.Fatalf("empty: %s", b)
	}
	_, b = post(t, ts.URL, "/v1/chat/completions", `{"model":"m","messages":[{"role":"user","content":"x"}]}`,
		map[string]string{"Authorization": "Bearer k", "X-Mock-Usage": "100,50,10,5"})
	if !strings.Contains(b, `"completion_tokens":50`) || !strings.Contains(b, `"prompt_tokens":110`) || !strings.Contains(b, `"cached_tokens":10`) {
		t.Fatalf("override: %s", b)
	}
}

func TestMaxTokensLength(t *testing.T) {
	_, ts := newSrv(t, Config{})
	_, b := post(t, ts.URL, "/v1/chat/completions", `{"model":"m","max_tokens":2,"messages":[{"role":"user","content":"a b c d"}]}`, bearer)
	if !strings.Contains(b, `"finish_reason":"length"`) || !strings.Contains(b, `"content":"echo: a"`) {
		t.Fatalf("%s", b)
	}
}

func TestCutAbortsMidStream(t *testing.T) {
	m, ts := newSrv(t, Config{CutAfter: 2})
	req, _ := http.NewRequest("POST", ts.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"mock-cut","stream":true,"messages":[{"role":"user","content":"a b c d e"}]}`))
	req.Header.Set("Authorization", "Bearer k")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, rerr := io.ReadAll(resp.Body)
	if rerr == nil {
		t.Fatalf("expected a transport error from the aborted stream, got body:\n%s", b)
	}
	if strings.Contains(string(b), "[DONE]") {
		t.Fatalf("stream must not finish:\n%s", b)
	}
	if got := strings.Count(string(b), `"content":"`); got < 2 {
		t.Fatalf("expected some chunks before the cut, got %d", got)
	}
	_ = m
}

func TestChunkDelayStreamsIncrementally(t *testing.T) {
	_, ts := newSrv(t, Config{ChunkDelay: 80 * time.Millisecond})
	req, _ := http.NewRequest("POST", ts.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"m","stream":true,"messages":[{"role":"user","content":"a b c d"}]}`))
	req.Header.Set("Authorization", "Bearer k")
	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	br := bufio.NewReader(resp.Body)
	line, _ := br.ReadString('\n')
	first := time.Since(start)
	_, _ = io.Copy(io.Discard, br)
	total := time.Since(start)
	if !strings.HasPrefix(line, "data: ") || first > total/2 {
		t.Fatalf("first=%s total=%s line=%q", first, total, line)
	}
}

func TestModelsAndCanceledTracking(t *testing.T) {
	m, ts := newSrv(t, Config{APIKeys: []string{"k1"}})
	req, _ := http.NewRequest("GET", ts.URL+"/v1/models", nil)
	req.Header.Set("Authorization", "Bearer k1")
	resp, _ := http.DefaultClient.Do(req)
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"mock-429"`) {
		t.Fatalf("%d %s", resp.StatusCode, b)
	}
	m.Reset()
	// a client that hangs up mid-stream is recorded as canceled
	slow := New(Config{ChunkDelay: 50 * time.Millisecond})
	ts2 := httptest.NewServer(slow)
	defer ts2.Close()
	req2, _ := http.NewRequest("POST", ts2.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"m","stream":true,"messages":[{"role":"user","content":"a b c d e f g h i j"}]}`))
	req2.Header.Set("Authorization", "Bearer k")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(resp2.Body)
	_, _ = br.ReadString('\n')
	resp2.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		rs := slow.Requests()
		if len(rs) == 1 && rs[0].Canceled {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected canceled request, got %+v", slow.Requests())
}
