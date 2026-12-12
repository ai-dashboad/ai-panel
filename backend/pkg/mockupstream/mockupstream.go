// Package mockupstream is a deterministic fake LLM vendor ("挡板服务").
//
// It speaks three wire protocols the way the real vendors do:
//
//	POST /v1/chat/completions  (OpenAI Chat Completions, JSON + SSE)
//	POST /v1/responses         (OpenAI Responses, JSON + SSE)
//	POST /v1/messages          (Anthropic Messages, JSON + SSE; needs x-api-key + anthropic-version)
//	GET  /v1/models
//
// Replies are echo-style so tests can assert on them, and failures can be
// injected through the model name (mock-429, mock-500, ...) or the
// X-Mock-Mode request header. See docs/MOCK_UPSTREAM.md.
//
// The package is usable in-process (httptest.NewServer(mockupstream.New(cfg)))
// and as a binary (cmd/mockupstream).
package mockupstream

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Failure / behaviour modes.
const (
	ModeNormal = ""
	Mode429    = "mock-429"
	Mode500    = "mock-500"
	Mode400    = "mock-400"
	Mode401    = "mock-401"
	ModeSlow   = "mock-slow"
	ModeCut    = "mock-cut"
	ModeEmpty  = "mock-empty"
)

// Config controls the mock. The zero value is usable.
type Config struct {
	// APIKeys is the allow list for bearer / x-api-key credentials.
	// Empty means "accept any non-empty key".
	APIKeys []string
	// ChunkDelay is the pause after every streamed event (default 0).
	ChunkDelay time.Duration
	// SlowLatency is how long mock-slow waits before answering (default 2s).
	SlowLatency time.Duration
	// RetryAfter is the Retry-After header value (seconds) sent by mock-429 (default "1").
	RetryAfter string
	// CutAfter is the number of content deltas mock-cut sends before
	// aborting the connection (default 2).
	CutAfter int
	// Usage, when set, overrides the usage reported on every reply (e.g. to exercise cache billing).
	Usage *Usage
	// DefaultMode applies when neither X-Mock-Mode nor a mock-* model is given.
	// Handy for pointing two Providers at two mocks, one of them always failing.
	DefaultMode string
}

// Request is a recorded inbound request (for test assertions).
type Request struct {
	Method   string
	Path     string
	Header   http.Header
	Body     []byte
	Mode     string
	Model    string
	Stream   bool
	Status   int   // status the mock answered with
	Usage    Usage // usage the mock reported (zero for errors)
	Canceled bool  // client went away / connection aborted while the mock was writing
	Finished bool  // handler ran to the end
}

// Usage is the token usage the mock reports.
type Usage struct {
	In, Out, CacheRead, CacheWrite int64
}

// Server is the mock http.Handler.
type Server struct {
	cfg Config
	mu  sync.Mutex
	rec []*Request
}

// New builds a mock upstream.
func New(cfg Config) *Server {
	if cfg.SlowLatency <= 0 {
		cfg.SlowLatency = 2 * time.Second
	}
	if cfg.RetryAfter == "" {
		cfg.RetryAfter = "1"
	}
	if cfg.CutAfter <= 0 {
		cfg.CutAfter = 2
	}
	return &Server{cfg: cfg}
}

// Requests returns a snapshot of recorded requests (oldest first).
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Request, len(s.rec))
	for i, r := range s.rec {
		out[i] = *r
	}
	return out
}

// Reset clears recorded requests.
func (s *Server) Reset() {
	s.mu.Lock()
	s.rec = nil
	s.mu.Unlock()
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case r.Method == http.MethodGet && path == "/v1/models":
		s.models(w, r)
	case r.Method == http.MethodPost && path == "/v1/chat/completions":
		s.handle(w, r, protoChat)
	case r.Method == http.MethodPost && path == "/v1/responses":
		s.handle(w, r, protoResponses)
	case r.Method == http.MethodPost && path == "/v1/messages":
		s.handle(w, r, protoAnthropic)
	default:
		writeErr(w, protoChat, http.StatusNotFound, "not_found_error", "unknown route: "+r.Method+" "+r.URL.Path)
	}
}

func (s *Server) newRecord(r *http.Request, body []byte) *Request {
	rec := &Request{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body}
	s.mu.Lock()
	s.rec = append(s.rec, rec)
	s.mu.Unlock()
	return rec
}

func (s *Server) update(rec *Request, fn func(*Request)) {
	s.mu.Lock()
	fn(rec)
	s.mu.Unlock()
}

func (s *Server) authorized(r *http.Request, p proto) bool {
	key := ""
	if p == protoAnthropic {
		key = r.Header.Get("x-api-key")
	} else {
		key = strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			key = ""
		}
	}
	if key == "" {
		return false
	}
	if len(s.cfg.APIKeys) == 0 {
		return true
	}
	for _, k := range s.cfg.APIKeys {
		if k == key {
			return true
		}
	}
	return false
}

func (s *Server) models(w http.ResponseWriter, r *http.Request) {
	rec := s.newRecord(r, nil)
	defer s.update(rec, func(x *Request) { x.Finished = true })
	key := r.Header.Get("x-api-key")
	if key == "" {
		key = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	if !s.keyAllowed(key) {
		s.update(rec, func(x *Request) { x.Status = 401 })
		writeErr(w, protoChat, 401, "invalid_request_error", "Incorrect API key provided.")
		return
	}
	s.update(rec, func(x *Request) { x.Status = 200 })
	ids := []string{"mock-gpt", "mock-claude", "mock-429", "mock-500", "mock-400", "mock-401", "mock-slow", "mock-cut", "mock-empty"}
	data := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		data = append(data, map[string]any{"id": id, "object": "model", "created": 1700000000, "owned_by": "mock"})
	}
	writeJSON(w, 200, map[string]any{"object": "list", "data": data})
}

func (s *Server) keyAllowed(key string) bool {
	if key == "" {
		return false
	}
	if len(s.cfg.APIKeys) == 0 {
		return true
	}
	for _, k := range s.cfg.APIKeys {
		if k == key {
			return true
		}
	}
	return false
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request, p proto) {
	body := readBody(r)
	rec := s.newRecord(r, body)
	defer s.update(rec, func(x *Request) { x.Finished = true })

	setStatus := func(code int) { s.update(rec, func(x *Request) { x.Status = code }) }

	if !s.authorized(r, p) {
		setStatus(401)
		writeErr(w, p, 401, "authentication_error", "invalid api key")
		return
	}
	if p == protoAnthropic && r.Header.Get("anthropic-version") == "" {
		setStatus(400)
		writeErr(w, p, 400, "invalid_request_error", "anthropic-version header is required")
		return
	}
	sc, err := parseScenario(p, body)
	if err != nil {
		setStatus(400)
		writeErr(w, p, 400, "invalid_request_error", "invalid JSON body: "+err.Error())
		return
	}
	mode := s.modeFor(r, sc.Model)
	s.update(rec, func(x *Request) { x.Mode = mode; x.Model = sc.Model; x.Stream = sc.Stream })

	if mode == ModeSlow {
		select {
		case <-time.After(s.cfg.SlowLatency):
		case <-r.Context().Done():
			s.update(rec, func(x *Request) { x.Canceled = true })
			return
		}
	}
	switch mode {
	case Mode429:
		setStatus(429)
		w.Header().Set("Retry-After", s.cfg.RetryAfter)
		writeErr(w, p, 429, "rate_limit_error", "mock: rate limited")
		return
	case Mode500:
		setStatus(500)
		writeErr(w, p, 500, "api_error", "mock: internal server error")
		return
	case Mode400:
		setStatus(400)
		writeErr(w, p, 400, "invalid_request_error", "mock: bad request")
		return
	case Mode401:
		setStatus(401)
		writeErr(w, p, 401, "authentication_error", "mock: invalid credentials")
		return
	}

	ov := usageOverride(r)
	if ov == nil {
		ov = s.cfg.Usage
	}
	rep := buildReply(sc, mode, ov)
	s.update(rec, func(x *Request) { x.Usage = rep.Usage })
	setStatus(200)
	delay := s.cfg.ChunkDelay
	if d, err := time.ParseDuration(strings.TrimSpace(r.Header.Get("X-Mock-Delay"))); err == nil && d >= 0 {
		delay = d
	}
	em := &emitter{w: w, r: r, delay: delay, mode: mode, cutAfter: s.cfg.CutAfter,
		onCancel: func() { s.update(rec, func(x *Request) { x.Canceled = true }) }}
	switch p {
	case protoChat:
		serveChat(em, sc, rep)
	case protoResponses:
		serveResponses(em, sc, rep)
	case protoAnthropic:
		serveAnthropic(em, sc, rep)
	}
}

func (s *Server) modeFor(r *http.Request, model string) string {
	if m := strings.TrimSpace(r.Header.Get("X-Mock-Mode")); m != "" {
		return strings.ToLower(m)
	}
	if strings.HasPrefix(model, "mock-") {
		switch model {
		case Mode429, Mode500, Mode400, Mode401, ModeSlow, ModeCut, ModeEmpty:
			return model
		}
	}
	return s.cfg.DefaultMode
}

// usageOverride reads "X-Mock-Usage: in,out[,cacheRead,cacheWrite]".
func usageOverride(r *http.Request) *Usage {
	v := strings.TrimSpace(r.Header.Get("X-Mock-Usage"))
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	var n [4]int64
	for i := 0; i < len(parts) && i < 4; i++ {
		n[i], _ = strconv.ParseInt(strings.TrimSpace(parts[i]), 10, 64)
	}
	return &Usage{In: n[0], Out: n[1], CacheRead: n[2], CacheWrite: n[3]}
}
