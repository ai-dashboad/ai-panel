package demo

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newGuard(t *testing.T, opts Options) (http.Handler, *int) {
	t.Helper()
	hits := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":200,"message":"Success","data":"reached"}`))
	})
	return ReadOnly(opts)(next), &hits
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "203.0.113.7:4444"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestReadOnlyRejectsMutations(t *testing.T) {
	h, hits := newGuard(t, Options{DocsURL: "https://docs.example.test"})
	cases := []struct{ method, path string }{
		{"POST", "/api/v1/keys"},
		{"PUT", "/api/v1/keys/abc"},
		{"PATCH", "/api/v1/admin/users/1"},
		{"DELETE", "/api/v1/providers/3"},
		{"POST", "/api/v1/admin/quota/allocate"},
		{"POST", "/api/v1/admin/pool/topup"},
		{"POST", "/api/v1/auth/register"},
		{"PUT", "/api/v1/users/me"},
		{"POST", "/api/v1/recharge/orders"},
		{"POST", "/api/v1/webhooks/recharge"},
		{"POST", "/api/v1/payment/notify/epay"},
		{"POST", "/v1/embeddings"},
		{"POST", "/v1/images/generations"},
		{"POST", "/v1/responses"},
		{"POST", "/api/v1/chat/../keys"},       // path traversal must not slip through
		{"POST", "//api/v1/keys"},              // double slash
		{"POST", "/api/v1/auth/login/../keys"}, // cleaned to /api/v1/keys
	}
	for _, c := range cases {
		rec := do(h, c.method, c.path, `{}`)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s: status %d, want 403", c.method, c.path, rec.Code)
			continue
		}
		var env struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("%s %s: bad envelope: %v", c.method, c.path, err)
		}
		if env.Code != 403 || !strings.Contains(env.Message, "Demo is read-only. Deploy your own in 1 minute: https://docs.example.test") {
			t.Errorf("%s %s: unexpected envelope %+v", c.method, c.path, env)
		}
	}
	if *hits != 0 {
		t.Fatalf("mutating requests reached the handler %d times", *hits)
	}
}

func TestReadOnlyAllowsReadsAndAllowlist(t *testing.T) {
	h, hits := newGuard(t, Options{})
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/v1/keys"},
		{"GET", "/api/v1/billing/usage/daily"},
		{"HEAD", "/api/v1/models"},
		{"OPTIONS", "/api/v1/keys"},
		{"GET", "/v1/models"},
		{"POST", "/api/v1/auth/login"},
		{"POST", "/api/v1/auth/logout"},
		{"GET", "/dashboard"},       // SPA route
		{"POST", "/some-spa-route"}, // not under /api or /v1
	} {
		before := *hits
		rec := do(h, c.method, c.path, `{}`)
		if rec.Code != http.StatusOK {
			t.Errorf("%s %s: status %d, want 200", c.method, c.path, rec.Code)
		}
		if *hits != before+1 {
			t.Errorf("%s %s did not reach the handler", c.method, c.path)
		}
	}
}

func TestReadOnlyMasksSecretGETs(t *testing.T) {
	h, hits := newGuard(t, Options{})
	for _, p := range []string{
		"/api/v1/admin/payment/settings",
		"/api/v1/admin/payments/config",
		"/api/v1/admin/support/settings",
		"/api/v1/providers/keys/3/reveal",
	} {
		rec := do(h, "GET", p, "")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"masked":true`) {
			t.Errorf("GET %s should be masked, got %d %s", p, rec.Code, rec.Body.String())
		}
	}
	if *hits != 0 {
		t.Fatal("masked GETs must not reach the real handler")
	}
	// Public payment config stays readable.
	rec := do(h, "GET", "/api/v1/payment/methods", "")
	if !strings.Contains(rec.Body.String(), "reached") {
		t.Fatalf("public payment endpoint should pass through, got %s", rec.Body.String())
	}
}

func TestMockChatOpenAI(t *testing.T) {
	h, hits := newGuard(t, Options{DocsURL: "https://docs.example.test"})
	for _, p := range []string{"/v1/chat/completions", "/api/v1/chat/completions"} {
		rec := do(h, "POST", p, `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`)
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", p, rec.Code, rec.Body.String())
		}
		var out struct {
			Object  string `json:"object"`
			Model   string `json:"model"`
			Choices []struct {
				Message struct{ Content string } `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out.Object != "chat.completion" || out.Model != "gpt-4o" || len(out.Choices) != 1 ||
			!strings.Contains(out.Choices[0].Message.Content, "https://docs.example.test") {
			t.Fatalf("unexpected completion: %s", rec.Body.String())
		}
		if rec.Header().Get("X-AI-Panel-Demo") != "sandbox" {
			t.Fatal("missing sandbox header")
		}
	}
	if *hits != 0 {
		t.Fatal("mock chat must never reach upstream handlers")
	}
}

func TestMockChatStreams(t *testing.T) {
	h, _ := newGuard(t, Options{})
	rec := do(h, "POST", "/v1/chat/completions", `{"model":"deepseek-chat","stream":true}`)
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content-type %q", ct)
	}
	sc := bufio.NewScanner(rec.Body)
	chunks, done := 0, false
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "data: [DONE]") {
			done = true
		} else if strings.HasPrefix(line, "data: {") {
			chunks++
		}
	}
	if chunks < 5 || !done {
		t.Fatalf("expected streamed chunks and [DONE], got chunks=%d done=%v", chunks, done)
	}
}

func TestMockAnthropic(t *testing.T) {
	h, _ := newGuard(t, Options{})
	rec := do(h, "POST", "/v1/messages", `{"model":"claude-sonnet-4","max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"type":"message"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", "/v1/messages", `{"model":"claude-sonnet-4","stream":true}`)
	body := rec.Body.String()
	for _, ev := range []string{"event: message_start", "event: content_block_delta", "event: message_stop"} {
		if !strings.Contains(body, ev) {
			t.Fatalf("stream missing %q", ev)
		}
	}
}

func TestMockChatDisabledAndRateLimited(t *testing.T) {
	h, _ := newGuard(t, Options{DisableMockChat: true})
	if rec := do(h, "POST", "/v1/chat/completions", `{}`); rec.Code != 403 {
		t.Fatalf("mock disabled should 403, got %d", rec.Code)
	}
	h2, _ := newGuard(t, Options{})
	limited := false
	for i := 0; i < 40; i++ {
		if rec := do(h2, "POST", "/v1/chat/completions", `{"model":"gpt-4o"}`); rec.Code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("expected per-IP sandbox rate limit")
	}
}

func TestEnvHelpers(t *testing.T) {
	t.Setenv("AI_PANEL_MODE", "")
	if Enabled() || Mode() != "production" {
		t.Fatal("unset must be production")
	}
	t.Setenv("AI_PANEL_MODE", "Demo")
	if !Enabled() || Mode() != "demo" {
		t.Fatal("AI_PANEL_MODE=Demo must enable demo")
	}
	t.Setenv("AI_PANEL_DOCS_URL", "")
	if DocsURL() != DefaultDocsURL {
		t.Fatal("docs default")
	}
	t.Setenv("AI_PANEL_DEMO_RESET_HOURS", "")
	if ResetInterval().Hours() != 6 {
		t.Fatalf("reset default %v", ResetInterval())
	}
	t.Setenv("AI_PANEL_DEMO_RESET_HOURS", "0.5")
	if ResetInterval().Minutes() != 30 {
		t.Fatalf("reset 0.5h %v", ResetInterval())
	}
	t.Setenv("AI_PANEL_DEMO_RESET_HOURS", "0")
	if ResetInterval() != 0 {
		t.Fatal("0 disables reset")
	}
}

// auth-core: every new mutating endpoint must be blocked on the read-only demo instance, and the
// harmless read-only ones must stay reachable.
func TestReadOnlyBlocksAuthCoreWrites(t *testing.T) {
	h, hits := newGuard(t, Options{DocsURL: "https://docs.example.test"})
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/v1/auth/mfa/verify"},
		{"POST", "/api/v1/auth/password/forgot"},
		{"POST", "/api/v1/auth/password/reset"},
		{"POST", "/api/v1/users/me/2fa/totp/setup"},
		{"POST", "/api/v1/users/me/2fa/totp/enable"},
		{"POST", "/api/v1/users/me/2fa/totp/disable"},
		{"POST", "/api/v1/users/me/2fa/recovery-codes/regenerate"},
	} {
		if rec := do(h, c.method, c.path, `{}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s: status %d, want 403", c.method, c.path, rec.Code)
		}
	}
	if *hits != 0 {
		t.Fatalf("%d blocked requests reached the handler", *hits)
	}
	for _, p := range []string{"/api/v1/auth/config", "/api/v1/users/me/security", "/api/v1/users/me/security/events"} {
		if rec := do(h, "GET", p, ""); rec.Code != http.StatusOK {
			t.Errorf("GET %s: status %d, want 200", p, rec.Code)
		}
	}
	if *hits != 3 {
		t.Fatalf("GET handlers reached: %d", *hits)
	}
}
