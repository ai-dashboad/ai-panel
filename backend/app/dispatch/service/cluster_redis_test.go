package service

// End-to-end tests for the Redis-backed limiter behind the real HTTP handlers (needs redis-server; skipped otherwise).

import (
	"context"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/cluster"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"github.com/ai-dashboad/ai-panel/backend/pkg/redisx"
	"github.com/ai-dashboad/ai-panel/backend/pkg/redisx/redistest"
)

func redisLimiter(t *testing.T, srv *redistest.Server, mode redisx.FailMode) *ratelimit.Redis {
	t.Helper()
	c, err := redisx.New(redisx.Config{URL: srv.URL(), Prefix: "e2e:", FailMode: mode, Timeout: 500 * time.Millisecond, ProbeInterval: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	l := ratelimit.NewRedis(ratelimit.RedisOptions{Client: c})
	t.Cleanup(func() { l.Close(); _ = c.Close() })
	return l
}

func (e *env) useLimiter(l ratelimit.Limiter, cfg ratelimit.Config) {
	e.svc.Limits = &LimitSettings{Limiter: l, Config: &cfg}
}

// Two gateway nodes (own DB, own HTTP server, own Redis connection) share one API key's RPM budget.
func TestRedisRPMSharedBetweenGatewayNodes(t *testing.T) {
	srv := redistest.Start(t)
	n1, n2 := newEnv(t), newEnv(t)
	cfg := ratelimit.Config{KeyDefault: ratelimit.Limits{RPM: 3}}
	n1.useLimiter(redisLimiter(t, srv, redisx.FailOpen), cfg)
	n2.useLimiter(redisLimiter(t, srv, redisx.FailOpen), cfg)
	n1.setup(mockupstream.Config{})
	n2.setup(mockupstream.Config{})
	body := buildReq(protoChat, "m1", "", "hi", false, false)

	var ok, limited int
	for i := 0; i < 6; i++ {
		e := n1
		if i%2 == 1 {
			e = n2
		}
		resp := e.do("/v1/chat/completions", body, nil)
		out := readBody(t, resp)
		switch resp.StatusCode {
		case 200:
			ok++
		case 429:
			limited++
			if ra, err := strconv.Atoi(resp.Header.Get("Retry-After")); err != nil || ra < 1 {
				t.Fatalf("Retry-After %q", resp.Header.Get("Retry-After"))
			}
		default:
			t.Fatalf("status %d: %s", resp.StatusCode, out)
		}
	}
	if ok != 3 || limited != 3 {
		t.Fatalf("ok=%d limited=%d, want 3/3 across both nodes", ok, limited)
	}
	if u := n1.svc.limiter().Usage("key:key1"); u.RPMUsed != 3 || u.InFlight != 0 {
		t.Fatalf("usage %+v", u)
	}
}

func TestRedisDownFailOpenServesAndFailClosedReturns503(t *testing.T) {
	srv := redistest.Start(t)

	open := newEnv(t)
	open.useLimiter(redisLimiter(t, srv, redisx.FailOpen), ratelimit.Config{KeyDefault: ratelimit.Limits{RPM: 100}})
	open.setup(mockupstream.Config{})
	closed := newEnv(t)
	closed.useLimiter(redisLimiter(t, srv, redisx.FailClosed), ratelimit.Config{KeyDefault: ratelimit.Limits{RPM: 100}})
	mock := closed.setup(mockupstream.Config{})

	srv.Stop()
	for _, client := range allProtos {
		body := buildReq(client, "m1", "", "hi", false, false)
		resp := open.do(clientPath(client), body, clientHeaders(client))
		if out := readBody(t, resp); resp.StatusCode != 200 {
			t.Fatalf("fail-open must keep serving, got %d: %s", resp.StatusCode, out)
		}

		resp = closed.do(clientPath(client), body, clientHeaders(client))
		out := readBody(t, resp)
		if resp.StatusCode != 503 {
			t.Fatalf("[%s] fail-closed: status %d want 503: %s", client, resp.StatusCode, out)
		}
		if resp.Header.Get("Retry-After") == "" {
			t.Fatalf("[%s] missing Retry-After", client)
		}
		typ, code, _ := errType(t, client, out)
		if (typ != "api_error" && typ != "server_error") || typ == "rate_limit_error" || (client != protoAnthropic && code != "rate_limiter_unavailable") {
			t.Fatalf("[%s] type=%q code=%q body=%s", client, typ, code, out)
		}
	}
	if n := len(mock.Requests()); n != 0 {
		t.Fatalf("a refused request reached the upstream (%d calls)", n)
	}
	if n := len(closed.holds()); n != 0 {
		t.Fatalf("a refused request must not place a hold: %d", n)
	}
}

// cluster.Install wires the Redis limiter process-wide and the admin stats report backend + connectivity.
func TestAdminStatsReportClusterBackend(t *testing.T) {
	stats := func(e *env) map[string]any {
		req := httptest.NewRequest("GET", "/api/v1/admin/system/stats", nil)
		ctx := context.WithValue(req.Context(), mw.CtxUserID, int64(1))
		ctx = context.WithValue(ctx, mw.CtxRole, "admin")
		rec := httptest.NewRecorder()
		e.svc.systemStats(rec, req.WithContext(ctx))
		m, err := jsonMap(rec.Body.Bytes())
		if err != nil || num(m["code"]) != 200 {
			t.Fatalf("%s", rec.Body.String())
		}
		return obj(m["data"])
	}

	e := newEnv(t)
	d := stats(e)
	cl := obj(d["cluster"])
	if cl["limiterBackend"] != "memory" || cl["keyPoolBackend"] != "memory" || cl["mode"] != "single-node" || cl["redis"] != nil {
		t.Fatalf("default must report memory/single-node: %v", cl)
	}
	if obj(d["rateLimit"]) == nil || obj(d["holds"]) == nil || obj(d["config"]) == nil { // existing fields untouched
		t.Fatalf("existing fields missing: %v", d)
	}

	srv := redistest.Start(t)
	c, err := redisx.New(redisx.Config{URL: srv.URL(), Prefix: "e2e:", Timeout: 300 * time.Millisecond, ProbeInterval: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	rt := cluster.Install(c)
	t.Cleanup(func() { cluster.Uninstall(); rt.Close() })
	e2 := newEnv(t)
	e2.svc.Limits = nil // use the process-wide (installed) limiter
	if e2.svc.limiter() != ratelimit.Limiter(rt.Limiter) {
		t.Fatal("ChatService must use the installed Redis limiter")
	}
	cl = obj(stats(e2)["cluster"])
	rd := obj(cl["redis"])
	if cl["limiterBackend"] != "redis" || cl["keyPoolBackend"] != "redis" || cl["mode"] != "shared" || rd["connected"] != true {
		t.Fatalf("cluster %v", cl)
	}
	if _, leaked := rd["url"]; leaked {
		t.Fatal("status must not expose the URL")
	}

	srv.Stop()
	deadline := time.Now().Add(5 * time.Second)
	for {
		cl = obj(stats(e2)["cluster"])
		if cl["mode"] == "degraded" && obj(cl["redis"])["connected"] == false {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("outage not reported: %v", cl)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if obj(cl["redis"])["lastError"] == "" {
		t.Fatalf("lastError missing: %v", cl)
	}
}
