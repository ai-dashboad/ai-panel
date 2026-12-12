package service

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// cErr is a protocol-neutral error.
type cErr struct {
	Status     int
	Kind       string // invalid_request_error | authentication_error | permission_error | not_found_error | rate_limit_error | api_error | overloaded_error | billing_error
	Code       string // optional machine code (OpenAI "code")
	Message    string
	RetryAfter time.Duration
	Timeout    bool // upstream timeout (header/idle/total): provider-level, no same-provider key retry
	Transport  bool // connection-level failure (refused/reset/DNS): provider-level
}

func (e *cErr) Error() string { return e.Message }

func kindForStatus(status int) string {
	switch {
	case status == 401:
		return "authentication_error"
	case status == 402:
		return "billing_error"
	case status == 403:
		return "permission_error"
	case status == 404:
		return "not_found_error"
	case status == 429:
		return "rate_limit_error"
	case status == 529:
		return "overloaded_error"
	case status >= 500:
		return "api_error"
	default:
		return "invalid_request_error"
	}
}

func newErr(status int, msg string) *cErr {
	return &cErr{Status: status, Kind: kindForStatus(status), Message: msg}
}

// parseUpstreamError extracts the message from either vendor's error body.
// secret is redacted from the message.
func parseUpstreamError(status int, body []byte, secret string) *cErr {
	e := newErr(status, "")
	if m, err := jsonMap(body); err == nil {
		if eo := obj(m["error"]); eo != nil {
			e.Message = str(eo["message"])
			e.Code = str(eo["code"])
		} else if s, ok := m["error"].(string); ok {
			e.Message = s
		} else if s, ok := m["message"].(string); ok {
			e.Message = s
		}
	}
	if e.Message == "" {
		e.Message = strings.TrimSpace(string(body))
	}
	if e.Message == "" {
		e.Message = http.StatusText(status)
	}
	if secret != "" {
		e.Message = strings.ReplaceAll(e.Message, secret, "***")
	}
	e.Message = truncate(e.Message, 500)
	return e
}

// parseRetryAfter understands delta-seconds and HTTP-date.
func parseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// errorBody renders a native error body for the given client protocol.
func errorBody(p pproto, e *cErr) []byte {
	if p == protoAnthropic {
		kind := e.Kind
		if kind == "" {
			kind = kindForStatus(e.Status)
		}
		return marshal(map[string]any{"type": "error", "error": map[string]any{"type": kind, "message": e.Message}})
	}
	typ := e.Kind
	switch typ {
	case "api_error", "overloaded_error":
		typ = "server_error"
	case "billing_error":
		typ = "insufficient_quota"
	}
	code := any(nil)
	if e.Code != "" {
		code = e.Code
	} else {
		switch e.Status {
		case 401:
			code = "invalid_api_key"
		case 402:
			code = "insufficient_quota"
		case 429:
			code = "rate_limit_exceeded"
		}
	}
	return marshal(map[string]any{"error": map[string]any{"message": e.Message, "type": typ, "param": nil, "code": code}})
}

// writeNativeError writes a protocol-native error response with a real HTTP status.
func writeNativeError(w http.ResponseWriter, p pproto, e *cErr) {
	w.Header().Set("Content-Type", "application/json")
	if e.RetryAfter > 0 {
		secs := int(e.RetryAfter.Seconds() + 0.5)
		if secs < 1 {
			secs = 1
		}
		if secs > 3600 {
			secs = 3600
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
	}
	status := e.Status
	if status == 0 {
		status = http.StatusInternalServerError
	}
	w.WriteHeader(status)
	_, _ = w.Write(errorBody(p, e))
}

// streamErrorEvent is the in-band error event/frame once a stream has started.
func streamErrorPayload(p pproto, msg string) (event string, data []byte) {
	switch p {
	case protoAnthropic:
		return "error", marshal(map[string]any{"type": "error", "error": map[string]any{"type": "api_error", "message": msg}})
	case protoResponses:
		return "error", marshal(map[string]any{"type": "error", "code": "upstream_error", "message": msg})
	default:
		return "", marshal(map[string]any{"error": map[string]any{"message": msg, "type": "server_error", "param": nil, "code": "upstream_error"}})
	}
}
