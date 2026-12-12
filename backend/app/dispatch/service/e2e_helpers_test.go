package service

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	panelKey = "sk-panel-test"
	upKey    = "sk-upstream-secret"
)

// env is a real gateway (dispatch handlers) on httptest + sqlite + mock upstreams.
type env struct {
	t   *testing.T
	db  *gorm.DB
	svc *ChatService
	gw  *httptest.Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dsn := "file:" + uuid.NewString() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&data.APIKey{}, &data.Provider{}, &data.Model{}, &data.ModelGroup{}, &data.ModelGroupMember{},
		&data.BillingAccount{}, &data.BillingRecord{}, &data.PoolAccount{}, &data.RoutingConfig{}, &data.RequestLog{}, &data.ProviderAPIKey{}, &data.BalanceHold{}, &data.QuotaLedger{}, &data.ModelMapping{}, &data.User{}); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(panelKey))
	db.Create(&data.APIKey{UserID: 1, KeyID: "key1", KeyHash: hex.EncodeToString(sum[:]), KeyPrefix: "sk-panel", Name: "t", Status: 1})
	db.Create(&data.PoolAccount{ID: 1, TotalBudget: 1000, Allocated: 100, Currency: "USD", UpdatedAt: time.Now()})
	db.Create(&data.BillingAccount{UserID: 1, Balance: 100, BillingRate: 1, Currency: "USD", UpdatedAt: time.Now()})
	svc := NewChatService(db)
	// own limiter per test: the process-wide one would share key "key1" counters across the whole suite
	svc.Limits = &LimitSettings{Limiter: ratelimit.NewMemory(ratelimit.MemoryOptions{})}
	svc.Timeouts = Timeouts{Header: 2 * time.Second, NonStream: 5 * time.Second, StreamIdle: 5 * time.Second}
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)
	gw := httptest.NewServer(mux)
	t.Cleanup(gw.Close)
	return &env{t: t, db: db, svc: svc, gw: gw}
}

// upstream starts a mock vendor and returns it with its URL.
func (e *env) upstream(cfg mockupstream.Config) (*mockupstream.Server, *httptest.Server) {
	if cfg.APIKeys == nil {
		cfg.APIKeys = []string{upKey}
	}
	m := mockupstream.New(cfg)
	ts := httptest.NewServer(m)
	e.t.Cleanup(ts.Close)
	return m, ts
}

// provider registers a Provider row pointing at url (the mock root).
func (e *env) provider(code, url string, proto pproto) data.Provider {
	base := url + "/v1"
	p := data.Provider{ProviderCode: code, ProviderName: code, BaseURL: base, APIKey: upKey,
		Protocol: string(proto), Enabled: true}
	if proto == protoChat {
		p.Protocol = "openai"
	}
	if err := e.db.Create(&p).Error; err != nil {
		e.t.Fatal(err)
	}
	return p
}

// model registers a billable model owned by providerCode.
func (e *env) model(id, providerCode string) data.Model {
	m := data.Model{ModelID: id, DisplayName: id, ProviderCode: providerCode, ModelType: "CHAT",
		InputPrice: 1, OutputPrice: 2, CacheReadPrice: 0.5, CacheWritePrice: 1.25, Enabled: true}
	if err := e.db.Create(&m).Error; err != nil {
		e.t.Fatal(err)
	}
	return m
}

// failover configures routing mode with an ordered provider list.
func (e *env) failover(codes ...string) {
	fo, _ := json.Marshal(codes[1:])
	e.db.Save(&data.RoutingConfig{ID: 1, Mode: "routing", DefaultProvider: codes[0], FailoverJSON: string(fo), UpdatedAt: time.Now()})
}

func (e *env) do(path, body string, hdr map[string]string) *http.Response {
	req, _ := http.NewRequest("POST", e.gw.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if hdr == nil {
		hdr = map[string]string{"Authorization": "Bearer " + panelKey}
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	return resp
}

func readBody(t *testing.T, r *http.Response) string {
	t.Helper()
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read body: %v (got %q)", err, b)
	}
	return string(b)
}

// waitLogs waits until n request-log rows exist (the log is written last) and returns them.
func (e *env) waitLogs(n int) []data.RequestLog {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var logs []data.RequestLog
		e.db.Order("id asc").Find(&logs)
		if len(logs) >= n {
			time.Sleep(30 * time.Millisecond) // make sure nothing else lands
			e.db.Order("id asc").Find(&logs)
			return logs
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("timed out waiting for %d request logs, have %d", n, len(logs))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (e *env) records() []data.BillingRecord {
	var rs []data.BillingRecord
	e.db.Order("id asc").Find(&rs)
	return rs
}

func (e *env) balance() float64 {
	var acc data.BillingAccount
	e.db.Where("user_id = ?", 1).First(&acc)
	return acc.Balance
}

// expectedCost mirrors the documented pricing used by env.model (no cache unless given).
func expectedCost(in, out, cacheR, cacheW int64) float64 {
	return (float64(in)*1 + float64(out)*2 + float64(cacheR)*0.5 + float64(cacheW)*1.25) / 1000
}

func near(a, b float64) bool { d := a - b; return d < 1e-9 && d > -1e-9 }

// ---------- client request builders (each protocol's native JSON) ----------

const toolSchema = `{"type":"object","properties":{"q":{"type":"string"}}}`

func clientPath(p pproto) string {
	switch p {
	case protoAnthropic:
		return "/v1/messages"
	case protoResponses:
		return "/v1/responses"
	}
	return "/v1/chat/completions"
}

func clientHeaders(p pproto) map[string]string {
	if p == protoAnthropic {
		return map[string]string{"x-api-key": panelKey, "anthropic-version": "2023-06-01"}
	}
	return map[string]string{"Authorization": "Bearer " + panelKey}
}

func jsonStr(v any) string { b, _ := json.Marshal(v); return string(b) }

// buildReq renders a first-turn request in the client protocol.
func buildReq(p pproto, model, system, prompt string, stream, tools bool) string {
	switch p {
	case protoAnthropic:
		m := map[string]any{"model": model, "max_tokens": 100, "stream": stream,
			"messages": []any{map[string]any{"role": "user", "content": prompt}}}
		if system != "" {
			m["system"] = system
		}
		if tools {
			m["tools"] = []any{map[string]any{"name": "get_weather", "description": "d", "input_schema": json.RawMessage(toolSchema)}}
			m["tool_choice"] = map[string]any{"type": "auto"}
		}
		return jsonStr(m)
	case protoResponses:
		m := map[string]any{"model": model, "stream": stream, "input": prompt}
		if system != "" {
			m["instructions"] = system
		}
		if tools {
			m["tools"] = []any{map[string]any{"type": "function", "name": "get_weather", "parameters": json.RawMessage(toolSchema)}}
		}
		return jsonStr(m)
	default:
		msgs := []any{}
		if system != "" {
			msgs = append(msgs, map[string]any{"role": "system", "content": system})
		}
		msgs = append(msgs, map[string]any{"role": "user", "content": prompt})
		m := map[string]any{"model": model, "stream": stream, "messages": msgs}
		if stream {
			m["stream_options"] = map[string]any{"include_usage": true}
		}
		if tools {
			m["tools"] = []any{map[string]any{"type": "function", "function": map[string]any{
				"name": "get_weather", "description": "d", "parameters": json.RawMessage(toolSchema)}}}
		}
		return jsonStr(m)
	}
}

// buildToolFollowUp renders the second turn: user, assistant tool call, tool result.
func buildToolFollowUp(p pproto, model, prompt, callID, args, result string, stream bool) string {
	switch p {
	case protoAnthropic:
		return jsonStr(map[string]any{"model": model, "max_tokens": 100, "stream": stream, "messages": []any{
			map[string]any{"role": "user", "content": prompt},
			map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "tool_use", "id": callID, "name": "get_weather", "input": json.RawMessage(args)}}},
			map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": callID, "content": result}}},
		}, "tools": []any{map[string]any{"name": "get_weather", "input_schema": json.RawMessage(toolSchema)}}})
	case protoResponses:
		return jsonStr(map[string]any{"model": model, "stream": stream, "input": []any{
			map[string]any{"role": "user", "content": prompt},
			map[string]any{"type": "function_call", "call_id": callID, "name": "get_weather", "arguments": args},
			map[string]any{"type": "function_call_output", "call_id": callID, "output": result},
		}, "tools": []any{map[string]any{"type": "function", "name": "get_weather", "parameters": json.RawMessage(toolSchema)}}})
	default:
		return jsonStr(map[string]any{"model": model, "stream": stream, "stream_options": map[string]any{"include_usage": true}, "messages": []any{
			map[string]any{"role": "user", "content": prompt},
			map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{map[string]any{"id": callID, "type": "function", "function": map[string]any{"name": "get_weather", "arguments": args}}}},
			map[string]any{"role": "tool", "tool_call_id": callID, "content": result},
		}, "tools": []any{map[string]any{"type": "function", "function": map[string]any{"name": "get_weather", "parameters": json.RawMessage(toolSchema)}}}})
	}
}

// ---------- client response parsers (what an SDK would see) ----------

type seen struct {
	Text     string
	Stop     string // canonical vocabulary
	ToolID   string
	ToolName string
	ToolArgs string
	In, Out  int64 // prompt (incl. cache) / completion tokens as the client sees them
	Done     bool  // protocol terminal marker observed
	Events   []string
}

func parseClient(t *testing.T, p pproto, body string, stream bool) seen {
	t.Helper()
	if !stream {
		return parseClientJSON(t, p, body)
	}
	return parseClientSSE(t, p, body)
}

func parseClientJSON(t *testing.T, p pproto, body string) seen {
	t.Helper()
	m, err := jsonMap([]byte(body))
	if err != nil {
		t.Fatalf("client body is not JSON: %v\n%s", err, body)
	}
	var s seen
	s.Done = true
	switch p {
	case protoAnthropic:
		if str(m["type"]) != "message" || str(m["role"]) != "assistant" {
			t.Fatalf("not an anthropic message: %s", body)
		}
		for _, it := range arr(m["content"]) {
			b := obj(it)
			switch str(b["type"]) {
			case "text":
				s.Text += str(b["text"])
			case "tool_use":
				s.ToolID, s.ToolName, s.ToolArgs = str(b["id"]), str(b["name"]), string(marshal(b["input"]))
			}
		}
		s.Stop = mapStopAnthropic(str(m["stop_reason"]))
		u := obj(m["usage"])
		s.In, s.Out = num(u["input_tokens"])+num(u["cache_read_input_tokens"])+num(u["cache_creation_input_tokens"]), num(u["output_tokens"])
	case protoResponses:
		if str(m["object"]) != "response" {
			t.Fatalf("not a responses object: %s", body)
		}
		r, err := parseResponsesResp([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		s.Text, s.Stop = r.Text, r.Stop
		if len(r.Tools) > 0 {
			s.ToolID, s.ToolName, s.ToolArgs = r.Tools[0].ID, r.Tools[0].Name, r.Tools[0].Args
		}
		u := obj(m["usage"])
		s.In, s.Out = num(u["input_tokens"]), num(u["output_tokens"])
	default:
		if str(m["object"]) != "chat.completion" {
			t.Fatalf("not a chat.completion: %s", body)
		}
		r, err := parseChatResp([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		s.Text, s.Stop = r.Text, r.Stop
		if len(r.Tools) > 0 {
			s.ToolID, s.ToolName, s.ToolArgs = r.Tools[0].ID, r.Tools[0].Name, r.Tools[0].Args
		}
		u := obj(m["usage"])
		s.In, s.Out = num(u["prompt_tokens"]), num(u["completion_tokens"])
	}
	return s
}

// parseClientSSE reads an SSE body the way an SDK would and validates the protocol envelope.
func parseClientSSE(t *testing.T, p pproto, body string) seen {
	t.Helper()
	var s seen
	rd := newSSEReader(strings.NewReader(body))
	blockOpen := map[int]bool{}
	for {
		ev, err := rd.Next()
		if err != nil {
			break
		}
		name := ev.Event
		if ev.Data == "[DONE]" {
			s.Done = true
			s.Events = append(s.Events, "[DONE]")
			continue
		}
		m, jerr := jsonMap([]byte(ev.Data))
		if jerr != nil {
			t.Fatalf("bad SSE JSON %q: %v", ev.Data, jerr)
		}
		switch p {
		case protoChat:
			if name != "" {
				t.Fatalf("chat stream must not use event: lines, got %q", name)
			}
			s.Events = append(s.Events, "chunk")
			if u := obj(m["usage"]); u != nil {
				s.In, s.Out = num(u["prompt_tokens"]), num(u["completion_tokens"])
			}
			ch := arr(m["choices"])
			if len(ch) == 0 {
				continue
			}
			c := obj(ch[0])
			d := obj(c["delta"])
			s.Text += str(d["content"])
			for _, tc := range arr(d["tool_calls"]) {
				t0 := obj(tc)
				fn := obj(t0["function"])
				if id := str(t0["id"]); id != "" {
					s.ToolID = id
				}
				if n := str(fn["name"]); n != "" {
					s.ToolName = n
				}
				s.ToolArgs += str(fn["arguments"])
			}
			if fr := str(c["finish_reason"]); fr != "" {
				s.Stop = mapStopChat(fr)
			}
		case protoAnthropic:
			typ := str(m["type"])
			if name != typ {
				t.Fatalf("anthropic event name %q != data.type %q", name, typ)
			}
			s.Events = append(s.Events, typ)
			switch typ {
			case "message_start":
				u := obj(obj(m["message"])["usage"])
				s.In = num(u["input_tokens"]) + num(u["cache_read_input_tokens"]) + num(u["cache_creation_input_tokens"])
			case "content_block_start":
				idx := int(num(m["index"]))
				blockOpen[idx] = true
				if cb := obj(m["content_block"]); str(cb["type"]) == "tool_use" {
					s.ToolID, s.ToolName = str(cb["id"]), str(cb["name"])
				}
			case "content_block_delta":
				idx := int(num(m["index"]))
				if !blockOpen[idx] {
					t.Fatalf("delta for unopened block %d", idx)
				}
				d := obj(m["delta"])
				s.Text += str(d["text"])
				s.ToolArgs += str(d["partial_json"])
			case "content_block_stop":
				delete(blockOpen, int(num(m["index"])))
			case "message_delta":
				s.Stop = mapStopAnthropic(str(obj(m["delta"])["stop_reason"]))
				u := obj(m["usage"])
				if n := num(u["output_tokens"]); n > 0 {
					s.Out = n
				}
				if n := num(u["input_tokens"]); n > 0 {
					s.In = n + num(u["cache_read_input_tokens"]) + num(u["cache_creation_input_tokens"])
				}
			case "message_stop":
				s.Done = true
				if len(blockOpen) != 0 {
					t.Fatalf("message_stop with open blocks %v", blockOpen)
				}
			}
		case protoResponses:
			typ := str(m["type"])
			if name != typ {
				t.Fatalf("responses event name %q != data.type %q", name, typ)
			}
			s.Events = append(s.Events, typ)
			switch typ {
			case "response.output_text.delta":
				s.Text += str(m["delta"])
			case "response.output_item.added":
				if it := obj(m["item"]); str(it["type"]) == "function_call" {
					s.ToolID, s.ToolName = str(it["call_id"]), str(it["name"])
				}
			case "response.function_call_arguments.delta":
				s.ToolArgs += str(m["delta"])
			case "response.completed", "response.incomplete":
				s.Done = true
				resp := obj(m["response"])
				u := obj(resp["usage"])
				s.In, s.Out = num(u["input_tokens"]), num(u["output_tokens"])
				s.Stop = responsesStop(resp, s.ToolName != "")
			}
		}
	}
	return s
}

// ---------- misc ----------

func lastMock(t *testing.T, m *mockupstream.Server) mockupstream.Request {
	t.Helper()
	rs := m.Requests()
	if len(rs) == 0 {
		t.Fatal("mock upstream received no request")
	}
	return rs[len(rs)-1]
}

func firstLineTimes(t *testing.T, resp *http.Response) (first, total time.Duration, body string) {
	t.Helper()
	defer resp.Body.Close()
	start := time.Now()
	br := bufio.NewReader(resp.Body)
	var sb strings.Builder
	for i := 0; ; i++ {
		line, err := br.ReadString('\n')
		sb.WriteString(line)
		if i == 0 {
			first = time.Since(start)
		}
		if err != nil {
			break
		}
	}
	return first, time.Since(start), sb.String()
}

// withMaxTokens sets the protocol-specific output limit on a client request body.
func withMaxTokens(t *testing.T, p pproto, body string, n int) string {
	t.Helper()
	m, err := jsonMap([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if p == protoResponses {
		m["max_output_tokens"] = n
	} else {
		m["max_tokens"] = n
	}
	return jsonStr(m)
}
