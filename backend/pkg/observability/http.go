package observability

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strings"
)

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, fmt.Errorf("hijack not supported")
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Capture5xxMiddleware reports API 5xx responses (except health probes).
func Capture5xxMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		if sw.status < 500 {
			return
		}
		path := r.URL.Path
		if path == "/healthz" || strings.HasPrefix(path, "/sentry-tunnel") {
			return
		}
		CaptureHTTPError(r, sw.status, fmt.Sprintf("HTTP %d %s %s", sw.status, r.Method, path), nil)
	})
}
