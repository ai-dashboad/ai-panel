package service

import (
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"gorm.io/gorm"
)

var resetLinkRe = regexp.MustCompile(`https://panel\.example\.test/reset-password\?token=([A-Za-z0-9_%\-]+)`)

func tokenFromMail(t *testing.T, body string) string {
	t.Helper()
	m := resetLinkRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no reset link in mail: %q", body)
	}
	tok, err := url.QueryUnescape(m[1])
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func init() {
	coreCase("config/capabilities", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvPublicURL, "")
		t.Setenv("AI_PANEL_SMTP_HOST", "")
		t.Setenv("AI_PANEL_SMTP_FROM", "")
		h := newCoreHarness(t, db, coreOpts{})
		code, e := h.do("GET", "/api/v1/auth/config", nil, reqOpt{})
		if code != 200 || e.Code != 200 {
			t.Fatalf("config: %d %d", code, e.Code)
		}
		d := e.obj(t)
		if d["passwordReset"] != false || d["captcha"] != nil || d["totp"] != true || d["registration"] != true {
			t.Fatalf("plain config: %v", d)
		}
		if _, ok := d["oauth"].([]interface{}); !ok {
			t.Fatalf("oauth must be an array, got %v", d["oauth"])
		}
		for _, k := range []string{"passkey", "qr"} {
			if _, ok := d[k].(bool); !ok {
				t.Fatalf("%s must be a boolean: %v", k, d[k])
			}
		}

		// SMTP alone is not enough: the link needs a trusted public URL
		h2 := newCoreHarness(t, db, coreOpts{mail: true})
		_, e = h2.do("GET", "/api/v1/auth/config", nil, reqOpt{})
		if e.obj(t)["passwordReset"] != false {
			t.Fatalf("passwordReset without PUBLIC_URL must be false: %v", e.obj(t))
		}
		t.Setenv(EnvPublicURL, "https://panel.example.test")
		h3 := newCoreHarness(t, db, coreOpts{mail: true, captcha: true})
		_, e = h3.do("GET", "/api/v1/auth/config", nil, reqOpt{})
		d = e.obj(t)
		if d["passwordReset"] != true {
			t.Fatalf("passwordReset: %v", d)
		}
		cp, _ := d["captcha"].(map[string]interface{})
		if cp["provider"] != "turnstile" || cp["siteKey"] != "site-key-public" || len(cp) != 2 {
			t.Fatalf("captcha: %v", d["captcha"])
		}
		if strings.Contains(string(e.Data), "secret") {
			t.Fatal("config must not expose secrets")
		}
	})

	coreCase("reset/forgot-and-reset-flow", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvPublicURL, "https://panel.example.test/")
		t.Setenv(EnvLoginMaxFails, "50")
		t.Setenv(EnvLoginIPMaxFails, "500")
		h := newCoreHarness(t, db, coreOpts{mail: true})
		n := h.seq()
		email := "reset" + n + "@example.test"
		u := h.addUser("reset"+n, email, "old-password-1")
		ip := h.ip(1)

		forgot := func(addr string, ip string) env {
			_, e := h.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": addr}, reqOpt{ip: ip})
			return e
		}
		known := forgot(email, ip)
		unknown := forgot("ghost"+n+"@example.test", h.ip(2))
		if known.Code != 200 || unknown.Code != 200 || string(known.Data) != string(unknown.Data) || known.Message != unknown.Message {
			t.Fatalf("forgot must answer identically: %d %s %q vs %d %s %q", known.Code, known.Data, known.Message, unknown.Code, unknown.Data, unknown.Message)
		}
		if known.obj(t)["ok"] != true {
			t.Fatalf("payload: %s", known.Data)
		}
		msgs := h.mail.all()
		if len(msgs) != 1 || msgs[0].To != email {
			t.Fatalf("exactly one mail to the real owner expected, got %d", len(msgs))
		}
		token := tokenFromMail(t, msgs[0].Body)
		if len(token) != 43 { // 32 random bytes, base64url without padding
			t.Fatalf("token length %d", len(token))
		}
		var row data.PasswordResetToken
		if err := db.Where("user_id = ?", u.ID).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		if row.TokenHash != sha256Hex(token) || strings.Contains(row.TokenHash, token) || row.UsedAt != nil {
			t.Fatalf("only the SHA-256 may be stored: %+v", row)
		}
		if d := row.ExpiresAt.Sub(row.CreatedAt); d != 30*time.Minute {
			t.Fatalf("expiry window %v", d)
		}

		reset := func(tok, pw string) env {
			_, e := h.do("POST", "/api/v1/auth/password/reset", map[string]string{"token": tok, "newPassword": pw}, reqOpt{ip: h.ip(3)})
			return e
		}
		if e := reset(token, "short"); e.Code != 400 {
			t.Fatalf("short password: %d", e.Code)
		}
		if e := reset(strings.Repeat("A", 73)+"x", strings.Repeat("p", 73)); e.Code != 400 {
			t.Fatalf("over-long password: %d", e.Code)
		}
		if e := reset("not-a-real-token", "new-password-1"); e.Code != 400 {
			t.Fatalf("unknown token: %d", e.Code)
		}
		// a failed attempt did not burn the token; now use it
		if e := reset(token, "new-password-1"); e.Code != 200 || e.obj(t)["ok"] != true {
			t.Fatalf("reset: %d %s", e.Code, e.Message)
		}
		if e := reset(token, "another-password-1"); e.Code != 400 {
			t.Fatalf("token reuse must fail: %d", e.Code)
		}
		if e := h.login("reset"+n, "old-password-1", reqOpt{ip: ip}); e.Code != 401 {
			t.Fatalf("old password must stop working: %d", e.Code)
		}
		h.token(h.login("reset"+n, "new-password-1", reqOpt{ip: ip}))
		// the owner is told
		if got := h.mail.to(email); len(got) != 2 || !strings.Contains(got[1].Subject, "password was changed") {
			t.Fatalf("password-changed notice missing: %d mails", len(got))
		}
		for _, m := range h.mail.all() {
			if strings.Contains(m.Body, "new-password-1") || strings.Contains(m.Body, "old-password-1") {
				t.Fatal("mail must not contain passwords")
			}
		}
	})

	coreCase("reset/expiry-and-sibling-tokens", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvPublicURL, "https://panel.example.test")
		h := newCoreHarness(t, db, coreOpts{mail: true})
		n := h.seq()
		email := "exp" + n + "@example.test"
		h.addUser("exp"+n, email, "old-password-1")
		forgot := func(ip string) {
			t.Helper()
			if _, e := h.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": strings.ToUpper(email)}, reqOpt{ip: ip}); e.Code != 200 {
				t.Fatalf("forgot: %d", e.Code)
			}
		}
		forgot(h.ip(1))
		old := tokenFromMail(t, h.mail.to(email)[0].Body)
		h.clock.Advance(31 * time.Minute)
		if _, e := h.do("POST", "/api/v1/auth/password/reset", map[string]string{"token": old, "newPassword": "new-password-1"}, reqOpt{ip: h.ip(2)}); e.Code != 400 {
			t.Fatalf("expired token must be refused: %d", e.Code)
		}
		// two live tokens: using one invalidates the other
		forgot(h.ip(3))
		h.clock.Advance(2 * time.Minute) // clear the per-mailbox limiter window
		h.svc.Limiter = newMemLimiter()
		forgot(h.ip(4))
		mails := h.mail.to(email)
		if len(mails) != 3 {
			t.Fatalf("mails: %d", len(mails))
		}
		t1, t2 := tokenFromMail(t, mails[1].Body), tokenFromMail(t, mails[2].Body)
		if t1 == t2 {
			t.Fatal("tokens must be unique")
		}
		if _, e := h.do("POST", "/api/v1/auth/password/reset", map[string]string{"token": t2, "newPassword": "new-password-1"}, reqOpt{ip: h.ip(5)}); e.Code != 200 {
			t.Fatalf("reset with newest token: %d", e.Code)
		}
		if _, e := h.do("POST", "/api/v1/auth/password/reset", map[string]string{"token": t1, "newPassword": "other-password-1"}, reqOpt{ip: h.ip(5)}); e.Code != 400 {
			t.Fatalf("sibling token must die with the reset: %d", e.Code)
		}
	})

	coreCase("reset/concurrent-use-of-one-token", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvPublicURL, "https://panel.example.test")
		t.Setenv(EnvLoginIPRPM, "100000")
		h := newCoreHarness(t, db, coreOpts{mail: true})
		n := h.seq()
		email := "race" + n + "@example.test"
		h.addUser("race"+n, email, "old-password-1")
		h.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": email}, reqOpt{ip: h.ip(1)})
		token := tokenFromMail(t, h.mail.to(email)[0].Body)
		var wg sync.WaitGroup
		var mu sync.Mutex
		ok := 0
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				_, e := h.do("POST", "/api/v1/auth/password/reset", map[string]string{"token": token, "newPassword": "new-password-" + string(rune('a'+i))}, reqOpt{ip: h.ip(10 + i)})
				if e.Code == 200 {
					mu.Lock()
					ok++
					mu.Unlock()
				}
			}(i)
		}
		wg.Wait()
		if ok != 1 {
			t.Fatalf("a reset token is single use: %d concurrent successes", ok)
		}
	})

	coreCase("reset/no-smtp-and-validation", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvPublicURL, "https://panel.example.test")
		t.Setenv("AI_PANEL_SMTP_HOST", "")
		t.Setenv("AI_PANEL_SMTP_FROM", "")
		h := newCoreHarness(t, db, coreOpts{})
		if _, e := h.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": "a@example.test"}, reqOpt{}); e.Code != 503 {
			t.Fatalf("no SMTP: want 503, got %d", e.Code)
		}
		h2 := newCoreHarness(t, db, coreOpts{mail: true})
		for _, bad := range []string{"", "not-an-email", "a@b.test\r\nBcc: x@y.test"} {
			if _, e := h2.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": bad}, reqOpt{ip: h2.ip(1)}); e.Code != 400 {
				t.Fatalf("email %q: %d", bad, e.Code)
			}
		}
		if len(h2.mail.all()) != 0 {
			t.Fatal("no mail for invalid input")
		}
		// without PUBLIC_URL a link cannot be built safely (Host header is never used)
		t.Setenv(EnvPublicURL, "")
		h3 := newCoreHarness(t, db, coreOpts{mail: true})
		if _, e := h3.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": "a@example.test"}, reqOpt{}); e.Code != 503 {
			t.Fatalf("no PUBLIC_URL: want 503, got %d", e.Code)
		}
	})

	coreCase("reset/rate-limits-and-captcha", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvPublicURL, "https://panel.example.test")
		t.Setenv(EnvLoginCaptchaAfter, "3")
		h := newCoreHarness(t, db, coreOpts{mail: true, captcha: true})
		n := h.seq()
		email := "bomb" + n + "@example.test"
		h.addUser("bomb"+n, email, "old-password-1")
		forgot := func(addr, ip, cap string) env {
			_, e := h.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": addr, "captchaToken": cap}, reqOpt{ip: ip})
			return e
		}
		// per mailbox: 3 per minute, regardless of the source IP; the same answer for unknown mailboxes
		var codes, ghost []int
		for i := 0; i < 4; i++ {
			c := ""
			if i >= 3 {
				c = "good-token"
			}
			codes = append(codes, forgot(email, h.ip(20+i), c).Code)
			ghost = append(ghost, forgot("ghost"+n+"@example.test", h.ip(30+i), c).Code)
		}
		if fmtInts(codes) != "[200 200 200 429]" ||
			fmtInts(codes) != fmtInts(ghost) {
			t.Fatalf("per-mailbox limit must not depend on existence: %v vs %v", codes, ghost)
		}
		if got := len(h.mail.to(email)); got != 3 {
			t.Fatalf("mails sent: %d", got)
		}
		// captcha demanded after CAPTCHA_AFTER requests for one mailbox within the hour
		h.clock.Advance(2 * time.Minute)
		h.svc.Limiter = newMemLimiter()
		if e := forgot(email, h.ip(50), ""); e.Code != 4301 {
			t.Fatalf("captcha must be demanded: %d", e.Code)
		}
		if e := forgot(email, h.ip(50), "good-token"); e.Code != 200 {
			t.Fatalf("solved captcha: %d", e.Code)
		}
		// per IP: 10 per minute
		h2 := newCoreHarness(t, db, coreOpts{mail: true})
		var last env
		for i := 0; i < 11; i++ {
			last = func() env {
				_, e := h2.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": "m" + string(rune('a'+i)) + n + "@example.test"}, reqOpt{ip: h2.ip(60)})
				return e
			}()
		}
		if last.Code != 429 || h2.retryAfter(last) < 1 {
			t.Fatalf("per-IP limit: %d %s", last.Code, last.Data)
		}
	})

	coreCase("reset/hourly-cap-per-account", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvPublicURL, "https://panel.example.test")
		h := newCoreHarness(t, db, coreOpts{mail: true})
		n := h.seq()
		email := "cap" + n + "@example.test"
		h.addUser("hcap"+n, email, "old-password-1")
		for i := 0; i < 8; i++ {
			h.clock.Advance(3 * time.Minute)
			h.svc.Limiter = newMemLimiter() // clear the one-minute limiter, keep the hourly DB cap
			if _, e := h.do("POST", "/api/v1/auth/password/forgot", map[string]string{"email": email}, reqOpt{ip: h.ip(70 + i)}); e.Code != 200 {
				t.Fatalf("forgot %d: %d", i, e.Code)
			}
		}
		if got := len(h.mail.to(email)); got != resetMaxPerHour {
			t.Fatalf("at most %d reset mails per hour per account, got %d", resetMaxPerHour, got)
		}
	})
}
