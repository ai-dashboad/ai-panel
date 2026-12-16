package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mailer"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// ---- shared harness of the auth-core tests ----
//
// All auth-core cases run inside ONE testpg.EachDB (SQLite always, PostgreSQL when a server can be
// started), so the PostgreSQL server is started once. Cases are registered with coreCase.

type coreTestCase struct {
	name string
	fn   func(t *testing.T, db *gorm.DB, driver string)
}

var coreCases []coreTestCase

func coreCase(name string, fn func(t *testing.T, db *gorm.DB, driver string)) {
	coreCases = append(coreCases, coreTestCase{name, fn})
}

func TestAuthCore(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		if _, err := data.MigrateUp(context.Background(), db, data.MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
			t.Fatal(err)
		}
		for _, c := range coreCases {
			c := c
			t.Run(c.name, func(t *testing.T) { c.fn(t, db, driver) })
		}
	})
}

type coreClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *coreClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}
func (c *coreClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type coreMail struct {
	mu   sync.Mutex
	msgs []mailer.Message
	err  error
}

func (m *coreMail) Send(_ context.Context, msg mailer.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.msgs = append(m.msgs, msg)
	return m.err
}
func (m *coreMail) all() []mailer.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]mailer.Message(nil), m.msgs...)
}
func (m *coreMail) to(addr string) []mailer.Message {
	var out []mailer.Message
	for _, x := range m.all() {
		if x.To == addr {
			out = append(out, x)
		}
	}
	return out
}

type coreCaptcha struct {
	valid string
	calls atomic.Int64
	err   error
}

func (c *coreCaptcha) Verify(_ context.Context, token, _ string) (bool, error) {
	c.calls.Add(1)
	if c.err != nil {
		return false, c.err
	}
	return token == c.valid && token != "", nil
}
func (c *coreCaptcha) SiteKey() string  { return "site-key-public" }
func (c *coreCaptcha) Provider() string { return "turnstile" }

type env struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (e env) obj(t *testing.T) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal(e.Data, &m); err != nil {
		t.Fatalf("data is not an object: %s", e.Data)
	}
	return m
}

var coreSeq atomic.Int64

type coreHarness struct {
	t     *testing.T
	db    *gorm.DB
	svc   *UserService
	jwt   *auth.Manager
	h     http.Handler
	clock *coreClock
	mail  *coreMail
	cap   *coreCaptcha
	n     int64
}

type coreOpts struct {
	mail    bool
	captcha bool
}

// newCoreHarness builds a UserService on db. Call t.Setenv for AI_PANEL_* BEFORE this (the
// configuration is resolved lazily, once per service).
func newCoreHarness(t *testing.T, db *gorm.DB, o coreOpts) *coreHarness {
	t.Helper()
	h := &coreHarness{t: t, db: db, clock: &coreClock{t: time.Now().UTC()}, n: coreSeq.Add(1)}
	h.jwt = auth.NewManager("core-test-secret-"+fmt.Sprint(h.n), 1)
	h.svc = &UserService{DB: db, JWT: h.jwt, Now: h.clock.Now, Limiter: ratelimit.NewMemory(ratelimit.MemoryOptions{})}
	h.svc.async = func(f func()) { f() }
	if o.mail {
		h.mail = &coreMail{}
		h.svc.Mailer = h.mail
	}
	if o.captcha {
		h.cap = &coreCaptcha{valid: "good-token"}
		h.svc.Captcha = h.cap
	}
	mux := http.NewServeMux()
	h.svc.RegisterRoutes(mux)
	h.h = mw.JWTOptional(h.jwt, h.db)(mux)
	return h
}

// ip returns a distinct public address per harness and index.
func (h *coreHarness) ip(i int) string {
	return fmt.Sprintf("198.%d.%d.%d", 18+h.n%200, (h.n/200)%250, i+1)
}

type reqOpt struct {
	ip, ua, token string
	xff           string
	peer          string
}

func (h *coreHarness) do(method, path string, body interface{}, o reqOpt) (int, env) {
	h.t.Helper()
	var rd *bytes.Reader
	if body == nil {
		rd = bytes.NewReader(nil)
	} else if s, ok := body.(string); ok {
		rd = bytes.NewReader([]byte(s))
	} else {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	ip := o.ip
	if ip == "" {
		ip = h.ip(0)
	}
	req.RemoteAddr = ip + ":40000"
	if o.peer != "" {
		req.RemoteAddr = o.peer + ":40000"
	}
	if o.xff != "" {
		req.Header.Set("X-Forwarded-For", o.xff)
	}
	if o.ua != "" {
		req.Header.Set("User-Agent", o.ua)
	}
	if o.token != "" {
		req.Header.Set("Authorization", "Bearer "+o.token)
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	var e env
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		h.t.Fatalf("%s %s: bad envelope %q", method, path, rec.Body.String())
	}
	return rec.Code, e
}

func (h *coreHarness) seq() string { return fmt.Sprintf("%d", coreSeq.Add(1)) }

// addUser creates an enabled user with a cheap bcrypt hash.
func (h *coreHarness) addUser(name, email, password string) data.User {
	h.t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		h.t.Fatal(err)
	}
	u := data.User{Username: name, Email: email, PasswordHash: string(hash), Role: "employee", Status: 1,
		CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := h.db.Create(&u).Error; err != nil {
		h.t.Fatal(err)
	}
	return u
}

// login posts to /auth/login.
func (h *coreHarness) login(ident, pw string, o reqOpt, extra ...string) env {
	h.t.Helper()
	body := map[string]string{"usernameOrEmail": ident, "password": pw}
	if len(extra) > 0 {
		body["captchaToken"] = extra[0]
	}
	_, e := h.do("POST", "/api/v1/auth/login", body, o)
	return e
}

func (h *coreHarness) token(e env) string {
	h.t.Helper()
	if e.Code != 200 {
		h.t.Fatalf("login failed: %d %s", e.Code, e.Message)
	}
	tok, _ := e.obj(h.t)["token"].(string)
	if tok == "" {
		h.t.Fatalf("no token in %s", e.Data)
	}
	return tok
}

func (h *coreHarness) retryAfter(e env) int {
	h.t.Helper()
	v, _ := e.obj(h.t)["retryAfter"].(float64)
	return int(v)
}

func contains(s string, subs ...string) bool {
	for _, x := range subs {
		if !strings.Contains(s, x) {
			return false
		}
	}
	return true
}

func countRows(t *testing.T, db *gorm.DB, model interface{}, where string, args ...interface{}) int64 {
	t.Helper()
	var n int64
	if err := db.Model(model).Where(where, args...).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func jsonUnmarshal(b []byte, v interface{}) error { return json.Unmarshal(b, v) }

func fmtInts(v []int) string { return fmt.Sprint(v) }

func newMemLimiter() ratelimit.Limiter { return ratelimit.NewMemory(ratelimit.MemoryOptions{}) }
