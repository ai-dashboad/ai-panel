package demo

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

// Options configures ReadOnly.
type Options struct {
	// DocsURL is embedded into the friendly 403 message. Empty = DocsURL().
	DocsURL string
	// DisableMockChat turns off the sandboxed /v1/chat/completions + /v1/messages mock
	// (those paths are then rejected like any other mutating request).
	DisableMockChat bool
}

// ReadOnlyMessage is the user-facing 403 text.
func ReadOnlyMessage(docsURL string) string {
	if strings.TrimSpace(docsURL) == "" {
		docsURL = DocsURL()
	}
	return "Demo is read-only. Deploy your own in 1 minute: " + docsURL
}

// allowedMutations are the only mutating endpoints that reach the real handlers.
// Everything else under /api/ and /v1/ is rejected in demo mode.
var allowedMutations = map[string]bool{
	"POST /api/v1/auth/login":  true, // sign in (read-only account)
	"POST /api/v1/auth/logout": true, // stateless; keeps the UI logout button silent
}

// mockChatPaths are answered locally by the sandbox mock; no upstream, no DB, no billing.
var mockChatPaths = map[string]string{
	"POST /v1/chat/completions":     "openai",
	"POST /api/v1/chat/completions": "openai",
	"POST /v1/messages":             "anthropic",
	"POST /api/v1/messages":         "anthropic",
}

// ReadOnly rejects every mutating request (POST/PUT/PATCH/DELETE) to /api/** and
// /v1/** with a friendly 403 envelope, except the allowlist above. It also masks
// secret-bearing GET endpoints (payment settings / key reveal). Install it only
// when Enabled().
func ReadOnly(opts Options) func(http.Handler) http.Handler {
	docs := opts.DocsURL
	if strings.TrimSpace(docs) == "" {
		docs = DocsURL()
	}
	limiter := newIPLimiter(30, time.Minute)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := cleanPath(r.URL.Path)
			guarded := strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/v1/") || p == "/api" || p == "/v1"

			switch r.Method {
			case http.MethodGet, http.MethodHead:
				if guarded && IsMaskedPath(p) {
					response.WriteOKMsg(w, map[string]interface{}{"masked": true}, "Hidden in demo mode")
					return
				}
				next.ServeHTTP(w, r)
				return
			case http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}

			if !guarded {
				next.ServeHTTP(w, r)
				return
			}
			key := r.Method + " " + p
			if allowedMutations[key] {
				next.ServeHTTP(w, r)
				return
			}
			if kind, ok := mockChatPaths[key]; ok && !opts.DisableMockChat {
				if !limiter.allow(clientIP(r)) {
					w.Header().Set("Retry-After", "60")
					response.WriteFail(w, http.StatusTooManyRequests, 429, "Demo sandbox rate limit reached, retry in a minute")
					return
				}
				if kind == "anthropic" {
					serveMockAnthropic(w, r, docs)
				} else {
					serveMockOpenAI(w, r, docs)
				}
				return
			}
			response.WriteFail(w, http.StatusForbidden, 403, ReadOnlyMessage(docs))
		})
	}
}

// IsMaskedPath reports GET paths whose payload may carry secrets (payment
// settings/credentials, upstream key reveal). They return an empty masked
// envelope in demo mode.
func IsMaskedPath(cleaned string) bool {
	p := strings.ToLower(cleaned)
	if strings.Contains(p, "/reveal") || strings.HasSuffix(p, "/secret") || strings.Contains(p, "/secrets") {
		return true
	}
	// Admin-side payment / support (helpdesk, bot) configuration only (public checkout config stays readable).
	if strings.HasPrefix(p, "/api/v1/admin/") && (strings.Contains(p, "payment") || strings.Contains(p, "support")) {
		for _, k := range []string{"setting", "config", "secret", "credential", "key"} {
			if strings.Contains(p, k) {
				return true
			}
		}
	}
	return false
}

func cleanPath(p string) string {
	if p == "" {
		return "/"
	}
	c := path.Clean(p)
	if !strings.HasPrefix(c, "/") {
		c = "/" + c
	}
	return c
}

func clientIP(r *http.Request) string {
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		return strings.TrimSpace(strings.Split(xf, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---- tiny fixed-window per-IP limiter (sandbox chat only) ----

type ipLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string]*ipWindow
}

type ipWindow struct {
	start time.Time
	n     int
}

func newIPLimiter(max int, window time.Duration) *ipLimiter {
	return &ipLimiter{max: max, window: window, hits: map[string]*ipWindow{}}
}

func (l *ipLimiter) allow(ip string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.hits) > 10000 {
		for k, v := range l.hits {
			if now.Sub(v.start) > l.window {
				delete(l.hits, k)
			}
		}
	}
	w := l.hits[ip]
	if w == nil || now.Sub(w.start) > l.window {
		l.hits[ip] = &ipWindow{start: now, n: 1}
		return true
	}
	w.n++
	return w.n <= l.max
}

// ---- sandbox chat mock ----

type mockReq struct {
	Model    string `json:"model"`
	Stream   bool   `json:"stream"`
	Messages []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"messages"`
}

func readMockReq(w http.ResponseWriter, r *http.Request) (mockReq, int) {
	var req mockReq
	body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	_ = json.Unmarshal(body, &req)
	return req, len(body)
}

func mockReply(model, docs string) string {
	if model == "" {
		model = "gpt-4o"
	}
	return fmt.Sprintf("Hello from the AI Panel public demo! This is a canned sandbox reply for model %s: "+
		"no upstream provider was called and nothing was billed. "+
		"Your request reached the gateway correctly — to get real completions, deploy your own AI Panel, add your provider keys and point your tools at it. "+
		"Setup takes about a minute: %s", model, docs)
}

func approxTokens(n int) int {
	t := n / 4
	if t < 1 {
		t = 1
	}
	return t
}

func serveMockOpenAI(w http.ResponseWriter, r *http.Request, docs string) {
	req, n := readMockReq(w, r)
	model := req.Model
	if model == "" {
		model = "gpt-4o"
	}
	text := mockReply(model, docs)
	words := strings.SplitAfter(text, " ")
	id := fmt.Sprintf("chatcmpl-demo-%d", time.Now().UnixNano()%1_000_000_000)
	created := time.Now().Unix()
	pt, ct := approxTokens(n), len(words)
	w.Header().Set("X-AI-Panel-Demo", "sandbox")

	if !req.Stream {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"id": id, "object": "chat.completion", "created": created, "model": model,
			"choices": []map[string]interface{}{{
				"index":         0,
				"message":       map[string]interface{}{"role": "assistant", "content": text},
				"finish_reason": "stop",
			}},
			"usage": map[string]int{"prompt_tokens": pt, "completion_tokens": ct, "total_tokens": pt + ct},
		})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	fl, _ := w.(http.Flusher)
	send := func(delta map[string]interface{}, finish interface{}, usage interface{}) {
		chunk := map[string]interface{}{
			"id": id, "object": "chat.completion.chunk", "created": created, "model": model,
			"choices": []map[string]interface{}{{"index": 0, "delta": delta, "finish_reason": finish}},
		}
		if usage != nil {
			chunk["usage"] = usage
		}
		b, _ := json.Marshal(chunk)
		fmt.Fprintf(w, "data: %s\n\n", b)
		if fl != nil {
			fl.Flush()
		}
	}
	send(map[string]interface{}{"role": "assistant", "content": ""}, nil, nil)
	for _, wd := range words {
		if r.Context().Err() != nil {
			return
		}
		send(map[string]interface{}{"content": wd}, nil, nil)
		time.Sleep(15 * time.Millisecond)
	}
	send(map[string]interface{}{}, "stop", map[string]int{"prompt_tokens": pt, "completion_tokens": ct, "total_tokens": pt + ct})
	fmt.Fprint(w, "data: [DONE]\n\n")
	if fl != nil {
		fl.Flush()
	}
}

func serveMockAnthropic(w http.ResponseWriter, r *http.Request, docs string) {
	req, n := readMockReq(w, r)
	model := req.Model
	if model == "" {
		model = "claude-sonnet-4"
	}
	text := mockReply(model, docs)
	words := strings.SplitAfter(text, " ")
	id := fmt.Sprintf("msg_demo_%d", time.Now().UnixNano()%1_000_000_000)
	pt, ct := approxTokens(n), len(words)
	w.Header().Set("X-AI-Panel-Demo", "sandbox")

	if !req.Stream {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"id": id, "type": "message", "role": "assistant", "model": model,
			"content":       []map[string]string{{"type": "text", "text": text}},
			"stop_reason":   "end_turn",
			"stop_sequence": nil,
			"usage":         map[string]int{"input_tokens": pt, "output_tokens": ct},
		})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	fl, _ := w.(http.Flusher)
	event := func(name string, payload map[string]interface{}) {
		b, _ := json.Marshal(payload)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b)
		if fl != nil {
			fl.Flush()
		}
	}
	event("message_start", map[string]interface{}{"type": "message_start", "message": map[string]interface{}{
		"id": id, "type": "message", "role": "assistant", "model": model, "content": []interface{}{},
		"stop_reason": nil, "usage": map[string]int{"input_tokens": pt, "output_tokens": 0},
	}})
	event("content_block_start", map[string]interface{}{"type": "content_block_start", "index": 0,
		"content_block": map[string]string{"type": "text", "text": ""}})
	for _, wd := range words {
		if r.Context().Err() != nil {
			return
		}
		event("content_block_delta", map[string]interface{}{"type": "content_block_delta", "index": 0,
			"delta": map[string]string{"type": "text_delta", "text": wd}})
		time.Sleep(15 * time.Millisecond)
	}
	event("content_block_stop", map[string]interface{}{"type": "content_block_stop", "index": 0})
	event("message_delta", map[string]interface{}{"type": "message_delta",
		"delta": map[string]interface{}{"stop_reason": "end_turn", "stop_sequence": nil},
		"usage": map[string]int{"output_tokens": ct}})
	event("message_stop", map[string]interface{}{"type": "message_stop"})
}
