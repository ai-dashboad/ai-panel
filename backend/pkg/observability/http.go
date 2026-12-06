package observability

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// TracingMiddleware wraps handlers with OpenTelemetry HTTP server instrumentation.
func TracingMiddleware(next http.Handler) http.Handler {
	return otelhttp.NewHandler(next, "ai-panel-gateway",
		otelhttp.WithSpanNameFormatter(func(operation string, r *http.Request) string {
			return r.Method + " " + r.URL.Path
		}),
	)
}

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

// Capture5xxMiddleware marks spans and records API 5xx responses (except health probes).
func Capture5xxMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		if sw.status < 500 {
			return
		}
		path := r.URL.Path
		if path == "/healthz" {
			return
		}
		span := trace.SpanFromContext(r.Context())
		if span.IsRecording() {
			span.SetStatus(codes.Error, fmt.Sprintf("HTTP %d", sw.status))
			span.SetAttributes(
				attribute.Int("http.status_code", sw.status),
				attribute.String("http.method", r.Method),
				attribute.String("http.route", path),
			)
		}
		CaptureHTTPError(r, sw.status, fmt.Sprintf("HTTP %d %s %s", sw.status, r.Method, path), nil)
	})
}

// RecoverMiddleware catches panics, records them on the active span, returns 500.
func RecoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				span := trace.SpanFromContext(r.Context())
				if span.IsRecording() {
					span.RecordError(fmt.Errorf("%v", rec))
					span.SetStatus(codes.Error, "panic")
				}
				tracer := otel.Tracer("ai-panel/observability")
				_, s := tracer.Start(r.Context(), "panic")
				s.RecordError(fmt.Errorf("%v", rec))
				s.End()
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// CaptureHTTPError records an HTTP error on the current span when present.
func CaptureHTTPError(r *http.Request, status int, message string, err error) {
	if r == nil {
		return
	}
	span := trace.SpanFromContext(r.Context())
	if !span.IsRecording() {
		return
	}
	if err != nil {
		span.RecordError(err)
	} else {
		span.RecordError(fmt.Errorf("%s", message))
	}
	span.SetStatus(codes.Error, message)
	span.SetAttributes(
		attribute.Int("http.status_code", status),
		attribute.String("http.method", r.Method),
		attribute.String("http.route", r.URL.Path),
	)
	_ = strings.TrimSpace
}
