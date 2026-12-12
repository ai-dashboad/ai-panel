package service

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"gorm.io/gorm"
)

type qrCodes struct{ code, poll string }

func (e *altEnv) qrCreate() qrCodes {
	e.t.Helper()
	r := e.do("POST", "/api/v1/auth/qr/create", map[string]any{}, "")
	if r.Code != 200 {
		e.t.Fatalf("qr create: %+v", r)
	}
	return qrCodes{code: str(r.Data, "code"), poll: str(r.Data, "pollToken")}
}

func (e *altEnv) qrStatus(c qrCodes) altResp {
	return e.do("GET", "/api/v1/auth/qr/status?code="+c.code+"&pollToken="+c.poll, nil, "")
}

func (e *altEnv) qrAct(action string, c qrCodes, tok string) altResp {
	return e.do("POST", "/api/v1/auth/qr/"+action, map[string]any{"code": c.code}, tok)
}

func TestAltQRLogin(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		e := altNewEnv(t, db)
		alice := e.mkUser("qr_alice", "pw-alice-123")
		mallory := e.mkUser("qr_mallory", "pw-mallory-1")

		t.Run("create_shape", func(t *testing.T) {
			r := e.do("POST", "/api/v1/auth/qr/create", map[string]any{}, "")
			if r.Code != 200 {
				t.Fatal(r)
			}
			code, poll := str(r.Data, "code"), str(r.Data, "pollToken")
			if len(code) < 40 || len(poll) < 40 || code == poll {
				t.Fatalf("codes must be high entropy and distinct: %q %q", code, poll)
			}
			if str(r.Data, "qrUrl") != altTestOrigin+"/qr-login?code="+code {
				t.Fatalf("qrUrl = %q", str(r.Data, "qrUrl"))
			}
			exp, err := time.Parse(time.RFC3339, str(r.Data, "expiresAt"))
			if err != nil || time.Until(exp) > 2*time.Minute+2*time.Second || time.Until(exp) < time.Minute {
				t.Fatalf("expiresAt = %v (%v)", exp, err)
			}
			// only digests are stored
			var n int64
			db.Model(&data.QRLogin{}).Where("code_hash = ? OR poll_hash = ?", code, poll).Count(&n)
			if n != 0 {
				t.Fatal("raw code/pollToken stored in the database")
			}
			// without PUBLIC_URL the request origin is used
			t.Setenv("AI_PANEL_PUBLIC_URL", "")
			r = e.do("POST", "/api/v1/auth/qr/create", map[string]any{}, "")
			if !strings.HasPrefix(str(r.Data, "qrUrl"), "http://example.com/qr-login?code=") {
				t.Fatalf("fallback qrUrl = %q", str(r.Data, "qrUrl"))
			}
		})

		t.Run("happy_path_and_one_time_result", func(t *testing.T) {
			c := e.qrCreate()
			st := e.qrStatus(c)
			dev, _ := st.Data["device"].(map[string]any)
			if st.Data["state"] != "pending" || dev["browser"] != "Chrome" || dev["os"] != "macOS" || dev["ip"] == "" {
				t.Fatalf("pending status: %+v", st.Data)
			}
			sc := e.qrAct("scan", c, e.token(alice))
			sdev, _ := sc.Data["device"].(map[string]any)
			if sc.Code != 200 || sdev["browser"] != "Chrome" || sdev["os"] != "macOS" || sdev["createdAt"] == nil {
				t.Fatalf("scan: %+v", sc)
			}
			if st := e.qrStatus(c); st.Data["state"] != "scanned" {
				t.Fatalf("after scan: %+v", st.Data)
			}
			// the scanner's own device is never revealed to the poller
			var scanned data.QRLogin
			db.Where("code_hash = ?", hashToken(c.code)).First(&scanned)
			if scanned.ScanIP == "" || scanned.UserID != alice.ID {
				t.Fatalf("scan not recorded: %+v", scanned)
			}
			if st := e.qrStatus(c); strings.Contains(st.Body, scanned.ScanIP) && scanned.ScanIP != scanned.ReqIP {
				t.Fatalf("status leaks scanner info: %s", st.Body)
			}
			if r := e.qrAct("approve", c, e.token(alice)); r.Code != 200 {
				t.Fatalf("approve: %+v", r)
			}
			final := e.qrStatus(c)
			if final.Data["state"] != "approved" || str(final.Data, "token") == "" || str(final.Data, "expiresAt") == "" {
				t.Fatalf("approved status: %+v", final.Data)
			}
			claims, err := e.jwt.Parse(str(final.Data, "token"))
			if err != nil || claims.UserID != alice.ID {
				t.Fatalf("session for wrong user: %v %+v", err, claims)
			}
			if u, _ := final.Data["user"].(map[string]any); u["username"] != "qr_alice" {
				t.Fatalf("user payload: %+v", final.Data["user"])
			}
			// one time only
			again := e.qrStatus(c)
			if again.Data["state"] != "expired" || str(again.Data, "token") != "" {
				t.Fatalf("second poll must not return a session: %+v", again.Data)
			}
		})

		t.Run("poll_token_is_required", func(t *testing.T) {
			c := e.qrCreate()
			e.qrAct("scan", c, e.token(alice))
			e.qrAct("approve", c, e.token(alice))
			// the QR code alone (what the approver sees) cannot collect the session
			for _, bad := range []qrCodes{{c.code, ""}, {c.code, "wrong"}, {c.code, c.code}, {"nope", c.poll}} {
				r := e.qrStatus(bad)
				if str(r.Data, "token") != "" || r.Data["state"] != "expired" {
					t.Fatalf("status with %+v leaked: %+v", bad, r.Data)
				}
			}
			// ...and the rightful poller still can
			if r := e.qrStatus(c); str(r.Data, "token") == "" {
				t.Fatalf("legit poll after bad attempts: %+v", r.Data)
			}
		})

		t.Run("approve_requires_scan_by_same_user", func(t *testing.T) {
			c := e.qrCreate()
			// approve without scan
			if r := e.qrAct("approve", c, e.token(alice)); r.Code != 403 {
				t.Fatalf("approve before scan = %+v", r)
			}
			if r := e.qrAct("deny", c, e.token(alice)); r.Code != 403 {
				t.Fatalf("deny before scan = %+v", r)
			}
			if st := e.qrStatus(c); st.Data["state"] != "pending" {
				t.Fatalf("state changed by a rejected approve: %+v", st.Data)
			}
			if r := e.qrAct("scan", c, e.token(alice)); r.Code != 200 {
				t.Fatal(r)
			}
			// another signed-in user cannot hijack: not scan, approve or deny
			if r := e.qrAct("approve", c, e.token(mallory)); r.Code != 403 {
				t.Fatalf("foreign approve = %+v", r)
			}
			if r := e.qrAct("deny", c, e.token(mallory)); r.Code != 403 {
				t.Fatalf("foreign deny = %+v", r)
			}
			if r := e.qrAct("scan", c, e.token(mallory)); r.Code != 409 {
				t.Fatalf("foreign re-scan = %+v", r)
			}
			// the legit scanner may re-scan (page reload) and then approve
			if r := e.qrAct("scan", c, e.token(alice)); r.Code != 200 {
				t.Fatalf("idempotent re-scan = %+v", r)
			}
			if r := e.qrAct("approve", c, e.token(alice)); r.Code != 200 {
				t.Fatal(r)
			}
			// cannot flip an approved code to denied, nor scan it again
			if r := e.qrAct("deny", c, e.token(alice)); r.Code == 200 {
				t.Fatalf("deny after approve = %+v", r)
			}
			if r := e.qrAct("scan", c, e.token(mallory)); r.Code == 200 {
				t.Fatalf("scan after approve = %+v", r)
			}
			// anonymous callers cannot act at all
			for _, a := range []string{"scan", "approve", "deny"} {
				if r := e.qrAct(a, c, ""); r.HTTP != 401 {
					t.Fatalf("anonymous %s = %d", a, r.HTTP)
				}
			}
		})

		t.Run("deny", func(t *testing.T) {
			c := e.qrCreate()
			e.qrAct("scan", c, e.token(alice))
			if r := e.qrAct("deny", c, e.token(alice)); r.Code != 200 {
				t.Fatal(r)
			}
			st := e.qrStatus(c)
			if st.Data["state"] != "denied" || str(st.Data, "token") != "" {
				t.Fatalf("denied status: %+v", st.Data)
			}
			if r := e.qrAct("approve", c, e.token(alice)); r.Code == 200 {
				t.Fatalf("approve after deny = %+v", r)
			}
			if st := e.qrStatus(c); str(st.Data, "token") != "" {
				t.Fatal("denied code yielded a session")
			}
		})

		t.Run("expiry", func(t *testing.T) {
			expire := func(c qrCodes) {
				if err := db.Model(&data.QRLogin{}).Where("code_hash = ?", hashToken(c.code)).
					Update("expires_at", time.Now().Add(-time.Second)).Error; err != nil {
					t.Fatal(err)
				}
			}
			c := e.qrCreate()
			expire(c)
			if st := e.qrStatus(c); st.Data["state"] != "expired" {
				t.Fatalf("expired pending: %+v", st.Data)
			}
			if r := e.qrAct("scan", c, e.token(alice)); r.Code != 404 {
				t.Fatalf("scan expired = %+v", r)
			}
			// scanned but not approved in time
			c = e.qrCreate()
			e.qrAct("scan", c, e.token(alice))
			expire(c)
			if r := e.qrAct("approve", c, e.token(alice)); r.Code != 404 {
				t.Fatalf("approve expired = %+v", r)
			}
			// approved but never collected
			c = e.qrCreate()
			e.qrAct("scan", c, e.token(alice))
			e.qrAct("approve", c, e.token(alice))
			expire(c)
			if st := e.qrStatus(c); st.Data["state"] != "expired" || str(st.Data, "token") != "" {
				t.Fatalf("stale approval collected: %+v", st.Data)
			}
		})

		t.Run("approval_leaves_time_to_collect", func(t *testing.T) {
			c := e.qrCreate()
			e.qrAct("scan", c, e.token(alice))
			// 2 seconds before the code would expire
			db.Model(&data.QRLogin{}).Where("code_hash = ?", hashToken(c.code)).Update("expires_at", time.Now().Add(2*time.Second))
			e.qrAct("approve", c, e.token(alice))
			var row data.QRLogin
			db.Where("code_hash = ?", hashToken(c.code)).First(&row)
			if time.Until(row.ExpiresAt) < 20*time.Second {
				t.Fatalf("approved code expires too soon: %v", time.Until(row.ExpiresAt))
			}
		})

		t.Run("concurrent_poll_yields_one_session", func(t *testing.T) {
			c := e.qrCreate()
			e.qrAct("scan", c, e.token(alice))
			e.qrAct("approve", c, e.token(alice))
			var wg sync.WaitGroup
			var mu sync.Mutex
			sessions := 0
			for i := 0; i < 10; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if r := e.qrStatus(c); str(r.Data, "token") != "" {
						mu.Lock()
						sessions++
						mu.Unlock()
					}
				}()
			}
			wg.Wait()
			if sessions != 1 {
				t.Fatalf("%d sessions issued for one approval", sessions)
			}
		})

		t.Run("concurrent_scan_single_winner", func(t *testing.T) {
			c := e.qrCreate()
			users := []data.User{alice, mallory, e.mkUser("qr_c1", "pw-c1-12345"), e.mkUser("qr_c2", "pw-c2-12345")}
			var wg sync.WaitGroup
			var mu sync.Mutex
			winners := map[int64]bool{}
			for _, u := range users {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if r := e.qrAct("scan", c, e.token(u)); r.Code == 200 {
						mu.Lock()
						winners[u.ID] = true
						mu.Unlock()
					}
				}()
			}
			wg.Wait()
			if len(winners) != 1 {
				t.Fatalf("%d users scanned the same code", len(winners))
			}
		})

		t.Run("disabled_account_gets_no_session", func(t *testing.T) {
			u := e.mkUser("qr_disabled", "pw-dis-12345")
			c := e.qrCreate()
			e.qrAct("scan", c, e.token(u))
			e.qrAct("approve", c, e.token(u))
			db.Model(&data.User{}).Where("id = ?", u.ID).Update("status", 0)
			r := e.qrStatus(c)
			if r.Code != 403 || str(r.Data, "token") != "" {
				t.Fatalf("disabled approver = %+v", r)
			}
		})

		t.Run("rate_limits", func(t *testing.T) {
			var last altResp
			for i := 0; i < 15; i++ {
				last = e.doFrom("POST", "/api/v1/auth/qr/create", map[string]any{}, "", "203.0.113.50")
				if last.Code == 429 {
					break
				}
			}
			if last.Code != 429 || last.Data["retryAfter"] == nil || last.Header.Get("Retry-After") == "" {
				t.Fatalf("create not limited: %+v", last)
			}
			// status polling is limited per IP as well
			c := e.qrCreate()
			limited := false
			for i := 0; i < 300; i++ {
				r := e.doFrom("GET", "/api/v1/auth/qr/status?code="+c.code+"&pollToken="+c.poll, nil, "", "203.0.113.51")
				if r.Code == 429 {
					limited = true
					break
				}
			}
			if !limited {
				t.Fatal("status polling is not rate limited")
			}
		})

		t.Run("demo_mode_blocks_create", func(t *testing.T) {
			t.Setenv("AI_PANEL_MODE", "demo")
			if r := e.do("POST", "/api/v1/auth/qr/create", map[string]any{}, ""); r.Code != 403 {
				t.Fatalf("qr create in demo = %+v", r)
			}
		})
	})
}

func TestAltParseUA(t *testing.T) {
	cases := []struct{ ua, browser, os string }{
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36", "Chrome", "macOS"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120 Safari/537.36 Edg/120.0", "Edge", "Windows"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Version/17.0 Mobile/15E148 Safari/604.1", "Safari", "iOS"},
		{"Mozilla/5.0 (X11; Linux x86_64; rv:121.0) Gecko/20100101 Firefox/121.0", "Firefox", "Linux"},
		{"Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 Chrome/120 Mobile Safari/537.36", "Chrome", "Android"},
		{"", "Unknown", "Unknown"},
	}
	for _, c := range cases {
		if b, o := altParseUA(c.ua); b != c.browser || o != c.os {
			t.Errorf("%q => %s/%s, want %s/%s", c.ua, b, o, c.browser, c.os)
		}
	}
}
