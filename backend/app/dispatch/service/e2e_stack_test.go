package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
	"github.com/ai-dashboad/ai-panel/backend/pkg/observability"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

// TestStreamsThroughGatewayMiddlewareStack makes sure none of the production
// wrappers (otel, status capture, recover, request id, CORS, kratos server) hides
// http.Flusher or buffers the stream, and that khttp.Timeout(0) leaves no deadline.
func TestStreamsThroughGatewayMiddlewareStack(t *testing.T) {
	e := newEnv(t)
	_, up := e.upstream(mockupstream.Config{ChunkDelay: 70 * time.Millisecond})
	e.provider("pa", up.URL, protoChat)
	e.model("m-stack", "pa")

	mux := http.NewServeMux()
	e.svc.RegisterRoutes(mux)
	var h http.Handler = mux
	h = mw.JWTOptional(nil, nil)(h)
	h = observability.Capture5xxMiddleware(h)
	h = observability.RecoverMiddleware(h)
	h = observability.TracingMiddleware(h)
	h = mw.RequestID(h)
	h = mw.CORS(h)
	srv := khttp.NewServer(khttp.Timeout(0))
	srv.HandlePrefix("/", h)
	ts := httptest.NewServer(srv)
	defer ts.Close()
	e.gw = ts // route e.do through the full stack

	resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-stack", "", "one two three four five six", true, false), nil)
	first, total, body := firstLineTimes(t, resp)
	if total < 400*time.Millisecond || first > total/2 {
		t.Fatalf("stream buffered by a middleware: first=%s total=%s", first, total)
	}
	if got := parseClient(t, protoChat, body, true); got.Text != "echo: one two three four five six" || !got.Done {
		t.Fatalf("%+v", got)
	}
}
