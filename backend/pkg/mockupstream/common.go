package mockupstream

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type proto int

const (
	protoChat proto = iota
	protoResponses
	protoAnthropic
)

// scenario is the protocol-independent view of a request the mock cares about.
type scenario struct {
	Model         string
	Stream        bool
	IncludeUsage  bool
	MaxTokens     int
	LastUser      string
	HasToolResult bool
	ToolResult    string
	Tools         []string
	InputWords    int
}

// reply is the deterministic answer derived from a scenario.
type reply struct {
	Chunks   []string // text deltas
	ToolName string
	ToolID   string
	ToolArgs []string // argument fragments (JSON split in pieces)
	Stop     string   // stop | length | tool_calls
	Usage    Usage
}

func (r reply) text() string { return strings.Join(r.Chunks, "") }
func (r reply) args() string { return strings.Join(r.ToolArgs, "") }

// EchoText is the exact text the mock answers with for a plain user prompt
// (whitespace is normalised to single spaces).
func EchoText(userText string) string {
	return "echo: " + strings.Join(strings.Fields(userText), " ")
}

func readBody(r *http.Request) []byte {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	return b
}

func parseScenario(p proto, body []byte) (scenario, error) {
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return scenario{}, err
	}
	sc := scenario{}
	sc.Model, _ = raw["model"].(string)
	sc.Stream, _ = raw["stream"].(bool)
	if so, ok := raw["stream_options"].(map[string]any); ok {
		sc.IncludeUsage, _ = so["include_usage"].(bool)
	}
	for _, k := range []string{"max_tokens", "max_completion_tokens", "max_output_tokens"} {
		if v, ok := raw[k].(float64); ok && v > 0 {
			sc.MaxTokens = int(v)
			break
		}
	}
	var texts []string
	switch p {
	case protoChat:
		scanChat(raw, &sc, &texts)
	case protoAnthropic:
		scanAnthropic(raw, &sc, &texts)
	case protoResponses:
		scanResponses(raw, &sc, &texts)
	}
	for _, t := range texts {
		sc.InputWords += len(strings.Fields(t))
	}
	if sc.InputWords == 0 {
		sc.InputWords = 1
	}
	return sc, nil
}

func toolNames(raw map[string]any) []string {
	var names []string
	arr, _ := raw["tools"].([]any)
	for _, t := range arr {
		m, _ := t.(map[string]any)
		if m == nil {
			continue
		}
		if n, _ := m["name"].(string); n != "" {
			names = append(names, n)
		} else if f, _ := m["function"].(map[string]any); f != nil {
			if n, _ := f["name"].(string); n != "" {
				names = append(names, n)
			}
		}
	}
	return names
}

// partsText concatenates text from a string or an array of {type,text} parts.
func partsText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		var sb strings.Builder
		for _, it := range t {
			m, _ := it.(map[string]any)
			if m == nil {
				continue
			}
			if s, ok := m["text"].(string); ok {
				sb.WriteString(s)
			}
		}
		return sb.String()
	}
	return ""
}

func scanChat(raw map[string]any, sc *scenario, texts *[]string) {
	sc.Tools = toolNames(raw)
	msgs, _ := raw["messages"].([]any)
	for _, it := range msgs {
		m, _ := it.(map[string]any)
		if m == nil {
			continue
		}
		role, _ := m["role"].(string)
		txt := partsText(m["content"])
		*texts = append(*texts, txt)
		switch role {
		case "user":
			sc.LastUser, sc.HasToolResult, sc.ToolResult = txt, false, ""
		case "tool":
			sc.HasToolResult, sc.ToolResult = true, txt
		}
	}
}

func scanAnthropic(raw map[string]any, sc *scenario, texts *[]string) {
	sc.Tools = toolNames(raw)
	*texts = append(*texts, partsText(raw["system"]))
	msgs, _ := raw["messages"].([]any)
	for _, it := range msgs {
		m, _ := it.(map[string]any)
		if m == nil {
			continue
		}
		role, _ := m["role"].(string)
		if role != "user" {
			*texts = append(*texts, partsText(m["content"]))
			continue
		}
		blocks, isArr := m["content"].([]any)
		if !isArr {
			txt := partsText(m["content"])
			*texts = append(*texts, txt)
			sc.LastUser, sc.HasToolResult, sc.ToolResult = txt, false, ""
			continue
		}
		var plain []string
		toolRes := ""
		hasRes := false
		for _, b := range blocks {
			bm, _ := b.(map[string]any)
			if bm == nil {
				continue
			}
			switch bm["type"] {
			case "tool_result":
				hasRes = true
				toolRes += partsText(bm["content"])
			case "text":
				plain = append(plain, partsText([]any{bm}))
			}
		}
		*texts = append(*texts, plain...)
		*texts = append(*texts, toolRes)
		if hasRes {
			sc.HasToolResult, sc.ToolResult = true, toolRes
		} else {
			sc.LastUser, sc.HasToolResult, sc.ToolResult = strings.Join(plain, ""), false, ""
		}
	}
}

func scanResponses(raw map[string]any, sc *scenario, texts *[]string) {
	sc.Tools = toolNames(raw)
	*texts = append(*texts, partsText(raw["instructions"]))
	switch in := raw["input"].(type) {
	case string:
		*texts = append(*texts, in)
		sc.LastUser = in
	case []any:
		for _, it := range in {
			m, _ := it.(map[string]any)
			if m == nil {
				continue
			}
			switch m["type"] {
			case "function_call_output":
				out, _ := m["output"].(string)
				*texts = append(*texts, out)
				sc.HasToolResult, sc.ToolResult = true, out
			case "function_call":
			default:
				txt := partsText(m["content"])
				*texts = append(*texts, txt)
				if role, _ := m["role"].(string); role == "user" {
					sc.LastUser, sc.HasToolResult, sc.ToolResult = txt, false, ""
				}
			}
		}
	}
}

// buildReply derives the deterministic answer.
func buildReply(sc scenario, mode string, override *Usage) reply {
	var rep reply
	rep.Stop = "stop"
	switch {
	case mode == ModeEmpty:
		// valid, empty completion
	case len(sc.Tools) > 0 && !sc.HasToolResult && strings.Contains(strings.ToLower(sc.LastUser), "use tool"):
		rep.ToolName = sc.Tools[0]
		rep.ToolID = "call_mock_1"
		rep.Stop = "tool_calls"
		args, _ := json.Marshal(map[string]string{"echo": strings.Join(strings.Fields(sc.LastUser), " ")})
		rep.ToolArgs = splitFixed(string(args), 8)
	default:
		text := EchoText(sc.LastUser)
		if sc.HasToolResult {
			text = "tool result: " + strings.Join(strings.Fields(sc.ToolResult), " ")
		}
		words := strings.Fields(text)
		for i, wd := range words {
			if i > 0 {
				wd = " " + wd
			}
			rep.Chunks = append(rep.Chunks, wd)
		}
		if sc.MaxTokens > 0 && len(rep.Chunks) > sc.MaxTokens {
			rep.Chunks = rep.Chunks[:sc.MaxTokens]
			rep.Stop = "length"
		}
	}
	rep.Usage = Usage{In: int64(sc.InputWords), Out: int64(len(rep.Chunks) + len(rep.ToolArgs))}
	if override != nil {
		rep.Usage = *override
	}
	return rep
}

func splitFixed(s string, n int) []string {
	var out []string
	for len(s) > n {
		out = append(out, s[:n])
		s = s[n:]
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeErr writes a protocol-native error body.
func writeErr(w http.ResponseWriter, p proto, code int, typ, msg string) {
	if p == protoAnthropic {
		writeJSON(w, code, map[string]any{
			"type":       "error",
			"error":      map[string]any{"type": typ, "message": msg},
			"request_id": "req_mock",
		})
		return
	}
	errCode := any(nil)
	if code == 401 {
		errCode = "invalid_api_key"
	}
	writeJSON(w, code, map[string]any{"error": map[string]any{
		"message": msg, "type": typ, "param": nil, "code": errCode,
	}})
}

// emitter writes SSE / JSON and implements delay, cut and cancel tracking.
type emitter struct {
	w        http.ResponseWriter
	r        *http.Request
	delay    time.Duration
	mode     string
	cutAfter int
	deltas   int
	seq      int
	onCancel func()
	canceled bool
}

func (e *emitter) header() {
	h := e.w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	e.w.WriteHeader(http.StatusOK)
	e.flush()
}

func (e *emitter) flush() {
	if f, ok := e.w.(http.Flusher); ok {
		f.Flush()
	}
}

func (e *emitter) alive() bool {
	if e.canceled {
		return false
	}
	if e.r.Context().Err() != nil {
		e.canceled = true
		if e.onCancel != nil {
			e.onCancel()
		}
		return false
	}
	return true
}

// event writes one SSE event; isDelta marks content deltas for mock-cut accounting.
// name may be empty (OpenAI chat has no event: line). Returns false once the client is gone.
func (e *emitter) event(name string, payload any, isDelta bool) bool {
	if !e.alive() {
		return false
	}
	if isDelta && e.mode == ModeCut && e.deltas >= e.cutAfter {
		e.flush()
		panic(http.ErrAbortHandler) // abort the TCP connection mid-stream
	}
	var data string
	switch v := payload.(type) {
	case string:
		data = v
	default:
		b, _ := json.Marshal(v)
		data = string(b)
	}
	var sb strings.Builder
	if name != "" {
		fmt.Fprintf(&sb, "event: %s\n", name)
	}
	fmt.Fprintf(&sb, "data: %s\n\n", data)
	if _, err := io.WriteString(e.w, sb.String()); err != nil {
		e.canceled = true
		if e.onCancel != nil {
			e.onCancel()
		}
		return false
	}
	e.flush()
	if isDelta {
		e.deltas++
	}
	if e.delay > 0 {
		select {
		case <-time.After(e.delay):
		case <-e.r.Context().Done():
		}
	}
	return true
}

// jsonBody writes a non-stream body. mock-cut sends half of it then aborts.
func (e *emitter) jsonBody(v any) {
	b, _ := json.Marshal(v)
	if e.mode == ModeCut {
		e.w.Header().Set("Content-Type", "application/json")
		e.w.Header().Set("Content-Length", fmt.Sprint(len(b)))
		e.w.WriteHeader(200)
		_, _ = e.w.Write(b[:len(b)/2])
		e.flush()
		panic(http.ErrAbortHandler)
	}
	e.w.Header().Set("Content-Type", "application/json")
	e.w.WriteHeader(200)
	_, _ = e.w.Write(b)
}

func (e *emitter) nextSeq() int { e.seq++; return e.seq - 1 }
