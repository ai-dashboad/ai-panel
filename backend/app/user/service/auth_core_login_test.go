package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func init() {
	coreCase("login/basic", func(t *testing.T, db *gorm.DB, _ string) {
		h := newCoreHarness(t, db, coreOpts{})
		n := h.seq()
		h.addUser("basic"+n, "basic"+n+"@example.test", "pw-basic-1")

		e := h.login("basic"+n, "pw-basic-1", reqOpt{ip: h.ip(1)})
		tok := h.token(e)
		res := e.obj(t)
		if res["expiresAt"] == nil || res["user"] == nil {
			t.Fatalf("LoginResult shape: %s", e.Data)
		}
		// by e-mail, and with different letter case
		h.token(h.login("basic"+n+"@example.test", "pw-basic-1", reqOpt{ip: h.ip(1)}))
		h.token(h.login("BASIC"+n+"@Example.test", "pw-basic-1", reqOpt{ip: h.ip(1)}))
		if _, me := h.do("GET", "/api/v1/users/me", nil, reqOpt{token: tok}); me.Code != 200 {
			t.Fatalf("session token must work on /users/me: %d", me.Code)
		}
		if e := h.login("basic"+n, "WRONG", reqOpt{ip: h.ip(1)}); e.Code != 401 || e.Message != "Invalid credentials" {
			t.Fatalf("wrong password: %d %q", e.Code, e.Message)
		}
		if _, e := h.do("POST", "/api/v1/auth/login", `{"usernameOrEmail":"","password":""}`, reqOpt{ip: h.ip(1)}); e.Code != 400 {
			t.Fatalf("empty credentials: %d", e.Code)
		}
		if _, e := h.do("POST", "/api/v1/auth/login", `not json`, reqOpt{ip: h.ip(1)}); e.Code != 400 {
			t.Fatalf("bad body: %d", e.Code)
		}
	})

	coreCase("login/disabled-account", func(t *testing.T, db *gorm.DB, _ string) {
		h := newCoreHarness(t, db, coreOpts{})
		n := h.seq()
		u := h.addUser("dis"+n, "dis"+n+"@example.test", "pw-disabled-1")
		if err := db.Model(&data.User{}).Where("id = ?", u.ID).Update("status", 0).Error; err != nil {
			t.Fatal(err)
		}
		if e := h.login("dis"+n, "pw-disabled-1", reqOpt{ip: h.ip(2)}); e.Code != 403 {
			t.Fatalf("disabled + right password: %d", e.Code)
		}
		// without the password nothing about the status is revealed
		if e := h.login("dis"+n, "nope", reqOpt{ip: h.ip(2)}); e.Code != 401 {
			t.Fatalf("disabled + wrong password must look like any wrong password: %d", e.Code)
		}
	})

	coreCase("login/lock-per-account-and-unknown-user-identical", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvLoginMaxFails, "3")
		t.Setenv(EnvLoginLockSeconds, "900")
		t.Setenv(EnvLoginIPMaxFails, "1000")
		h := newCoreHarness(t, db, coreOpts{})
		n := h.seq()
		h.addUser("lock"+n, "lock"+n+"@example.test", "pw-lock-1234")

		seq := func(ident string, ip string) (codes []int, msgs []string) {
			for i := 0; i < 3; i++ {
				e := h.login(ident, "bad-password", reqOpt{ip: ip})
				codes = append(codes, e.Code)
				msgs = append(msgs, e.Message)
			}
			return
		}
		kc, km := seq("lock"+n, h.ip(3))
		uc, um := seq("ghost"+n, h.ip(4))
		for i := range kc {
			if kc[i] != uc[i] {
				t.Fatalf("known vs unknown user answer differently at step %d: %v vs %v (%v / %v)", i, kc, uc, km, um)
			}
		}
		if fmt.Sprint(kc) != "[401 401 429]" {
			t.Fatalf("expected two 401 then a 429 on the third failure, got %v", kc)
		}
		if km[0] != um[0] || km[0] != "Invalid credentials" {
			t.Fatalf("unknown user and wrong password must carry the same message: %q vs %q", km[0], um[0])
		}

		// locked: even the correct password is refused, from any IP, and retryAfter is sane
		e := h.login("lock"+n, "pw-lock-1234", reqOpt{ip: h.ip(5)})
		if e.Code != 429 {
			t.Fatalf("correct password while locked must be refused, got %d", e.Code)
		}
		if ra := h.retryAfter(e); ra < 1 || ra > 900 {
			t.Fatalf("retryAfter %d", ra)
		}
		// the lock is case-insensitive per account
		if e := h.login("LOCK"+n, "pw-lock-1234", reqOpt{ip: h.ip(5)}); e.Code != 429 {
			t.Fatalf("upper-case spelling must hit the same lock: %d", e.Code)
		}
		// requests while locked do not extend it
		before := h.retryAfter(h.login("lock"+n, "x", reqOpt{ip: h.ip(5)}))
		h.clock.Advance(60 * time.Second)
		after := h.retryAfter(h.login("lock"+n, "x", reqOpt{ip: h.ip(5)}))
		if after >= before {
			t.Fatalf("lock must run down while attempts are refused: %d -> %d", before, after)
		}
		// the lock ends
		h.clock.Advance(901 * time.Second)
		h.token(h.login("lock"+n, "pw-lock-1234", reqOpt{ip: h.ip(5)}))
		// success clears the counter: two more failures are not yet a lock
		for i := 0; i < 2; i++ {
			if e := h.login("lock"+n, "bad", reqOpt{ip: h.ip(5)}); e.Code != 401 {
				t.Fatalf("counter must start from zero after success: %d", e.Code)
			}
		}
	})

	coreCase("login/lock-per-ip", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvLoginMaxFails, "100")
		t.Setenv(EnvLoginIPMaxFails, "4")
		h := newCoreHarness(t, db, coreOpts{})
		n := h.seq()
		h.addUser("iplock"+n, "iplock"+n+"@example.test", "pw-ip-lock-1")
		bad, good := h.ip(10), h.ip(11)
		var codes []int
		for i := 0; i < 4; i++ { // four DIFFERENT accounts from one address
			codes = append(codes, h.login(fmt.Sprintf("nobody%s-%d", n, i), "x", reqOpt{ip: bad}).Code)
		}
		if fmt.Sprint(codes) != "[401 401 401 429]" {
			t.Fatalf("ip lock sequence %v", codes)
		}
		if e := h.login("iplock"+n, "pw-ip-lock-1", reqOpt{ip: bad}); e.Code != 429 {
			t.Fatalf("locked IP must be refused even with a valid account: %d", e.Code)
		}
		h.token(h.login("iplock"+n, "pw-ip-lock-1", reqOpt{ip: good})) // other address unaffected
		h.clock.Advance(16 * time.Minute)
		h.token(h.login("iplock"+n, "pw-ip-lock-1", reqOpt{ip: bad}))
	})

	coreCase("login/captcha-threshold", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvLoginMaxFails, "50")
		t.Setenv(EnvLoginIPMaxFails, "500")
		t.Setenv(EnvLoginCaptchaAfter, "3")
		h := newCoreHarness(t, db, coreOpts{captcha: true})
		n := h.seq()
		h.addUser("cap"+n, "cap"+n+"@example.test", "pw-captcha-1")
		ip := h.ip(20)
		var codes []int
		for i := 0; i < 3; i++ {
			codes = append(codes, h.login("cap"+n, "bad", reqOpt{ip: ip}).Code)
		}
		if fmt.Sprint(codes) != "[401 401 4301]" {
			t.Fatalf("captcha must be demanded once CAPTCHA_AFTER failures happened: %v", codes)
		}
		e := h.login("cap"+n, "bad", reqOpt{ip: ip})
		if e.Code != 4301 || e.obj(t)["captchaRequired"] != true {
			t.Fatalf("4301 payload: %d %s", e.Code, e.Data)
		}
		if e := h.login("cap"+n, "pw-captcha-1", reqOpt{ip: ip}); e.Code != 4301 {
			t.Fatalf("correct password without captcha must still be refused: %d", e.Code)
		}
		if e := h.login("cap"+n, "pw-captcha-1", reqOpt{ip: ip}, "forged"); e.Code != 4301 {
			t.Fatalf("invalid captcha token: %d", e.Code)
		}
		if e := h.login("cap"+n, "bad", reqOpt{ip: ip}, "good-token"); e.Code != 401 {
			t.Fatalf("solved captcha + wrong password is an ordinary 401, got %d", e.Code)
		}
		// the same demand applies to a different account from the same IP (IP counter)
		if e := h.login("other"+n, "x", reqOpt{ip: ip}); e.Code != 4301 {
			t.Fatalf("ip counter must also demand captcha: %d", e.Code)
		}
		h.cap.err = fmt.Errorf("provider down")
		if e := h.login("cap"+n, "pw-captcha-1", reqOpt{ip: ip}, "good-token"); e.Code != 4301 {
			t.Fatalf("provider outage must fail closed: %d", e.Code)
		}
		h.cap.err = nil
		h.token(h.login("cap"+n, "pw-captcha-1", reqOpt{ip: ip}, "good-token"))
		// account counter cleared; a fresh IP is not asked for a captcha
		h.token(h.login("cap"+n, "pw-captcha-1", reqOpt{ip: h.ip(21)}))
	})

	coreCase("login/no-captcha-when-not-configured", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvLoginMaxFails, "50")
		t.Setenv(EnvLoginIPMaxFails, "500")
		t.Setenv("AI_PANEL_TURNSTILE_SITE_KEY", "")
		t.Setenv("AI_PANEL_TURNSTILE_SECRET", "")
		h := newCoreHarness(t, db, coreOpts{})
		n := h.seq()
		h.addUser("nocap"+n, "nocap"+n+"@example.test", "pw-nocap-1")
		for i := 0; i < 8; i++ {
			if e := h.login("nocap"+n, "bad", reqOpt{ip: h.ip(22)}); e.Code != 401 {
				t.Fatalf("attempt %d: %d (4301 must never appear without a configured captcha)", i, e.Code)
			}
		}
	})

	coreCase("login/concurrent-failures-lock", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvLoginMaxFails, "5")
		t.Setenv(EnvLoginIPMaxFails, "1000")
		h := newCoreHarness(t, db, coreOpts{})
		n := h.seq()
		h.addUser("conc"+n, "conc"+n+"@example.test", "pw-conc-1234")
		var wg sync.WaitGroup
		var mu sync.Mutex
		codes := map[int]int{}
		for i := 0; i < 24; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				e := h.login("conc"+n, "bad", reqOpt{ip: h.ip(30 + i)})
				mu.Lock()
				codes[e.Code]++
				mu.Unlock()
			}(i)
		}
		wg.Wait()
		if codes[200] != 0 || codes[401] != 4 || codes[401]+codes[429] != 24 {
			t.Fatalf("outcomes %v", codes)
		}
		if e := h.login("conc"+n, "pw-conc-1234", reqOpt{ip: h.ip(99)}); e.Code != 429 {
			t.Fatalf("after the burst the account must be locked: %d", e.Code)
		}
	})

	coreCase("login/unknown-user-costs-a-bcrypt", func(t *testing.T, db *gorm.DB, _ string) {
		if testing.Short() {
			t.Skip("timing check")
		}
		t.Setenv(EnvLoginMaxFails, "1000")
		t.Setenv(EnvLoginIPMaxFails, "1000")
		t.Setenv(EnvLoginIPRPM, "100000")
		h := newCoreHarness(t, db, coreOpts{})
		n := h.seq()
		hash, _ := bcrypt.GenerateFromPassword([]byte("pw-timing-1"), bcrypt.DefaultCost)
		u := data.User{Username: "timing" + n, Email: "timing" + n + "@example.test", PasswordHash: string(hash), Role: "employee", Status: 1}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		measure := func(ident string) time.Duration {
			var ds []time.Duration
			for i := 0; i < 8; i++ {
				st := time.Now()
				if e := h.login(ident, "wrong-pw", reqOpt{ip: h.ip(40)}); e.Code != 401 {
					t.Fatalf("%s: %d", ident, e.Code)
				}
				ds = append(ds, time.Since(st))
			}
			sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
			return ds[0] // the fastest sample is the least disturbed by CPU contention
		}
		known, unknown := measure("timing"+n), measure("nobody-timing"+n)
		t.Logf("fastest wrong-password: known=%v unknown=%v", known, unknown)
		if unknown < 15*time.Millisecond {
			t.Fatalf("unknown account answered in %v: a bcrypt comparison is skipped", unknown)
		}
		r := float64(unknown) / float64(known)
		if r < 0.5 || r > 2 {
			t.Fatalf("known/unknown timing differs too much: %v vs %v", known, unknown)
		}
	})

	coreCase("login/events-and-new-device-alert", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvLoginMaxFails, "50")
		t.Setenv(EnvLoginIPMaxFails, "500")
		t.Setenv(EnvPublicURL, "https://panel.example.test/")
		h := newCoreHarness(t, db, coreOpts{mail: true})
		n := h.seq()
		email := "ev" + n + "@example.test"
		u := h.addUser("ev"+n, email, "pw-events-1")
		const chrome = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
		const chrome2 = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/127.0.0.0 Safari/537.36"
		const firefox = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:128.0) Gecko/20100101 Firefox/128.0"

		ipA := fmt.Sprintf("203.0.%d.10", 1+h.n%200)
		ipA2 := fmt.Sprintf("203.0.%d.99", 1+h.n%200) // same /24
		ipB := fmt.Sprintf("203.9.%d.10", 1+h.n%200)

		tok := h.token(h.login("ev"+n, "pw-events-1", reqOpt{ip: ipA, ua: chrome}))
		if got := len(h.mail.to(email)); got != 0 {
			t.Fatalf("the very first sign-in must not trigger an alert, got %d mails", got)
		}
		h.token(h.login("ev"+n, "pw-events-1", reqOpt{ip: ipA2, ua: chrome2})) // same family + /24, new browser version
		if got := len(h.mail.to(email)); got != 0 {
			t.Fatalf("same device must not alert: %d", got)
		}
		h.token(h.login("ev"+n, "pw-events-1", reqOpt{ip: ipA, ua: firefox})) // new UA family
		if got := len(h.mail.to(email)); got != 1 {
			t.Fatalf("new browser must alert once, got %d", got)
		}
		h.token(h.login("ev"+n, "pw-events-1", reqOpt{ip: ipB, ua: chrome})) // new network
		msgs := h.mail.to(email)
		if len(msgs) != 2 {
			t.Fatalf("new network must alert, got %d mails", len(msgs))
		}
		if !contains(msgs[1].Body, ipB, "Chrome on macOS", "https://panel.example.test") {
			t.Fatalf("alert body lacks device facts: %q", msgs[1].Body)
		}
		for _, m := range msgs {
			if contains(m.Body, "pw-events-1") || contains(m.Subject, "pw-events-1") {
				t.Fatal("mail must never contain the password")
			}
		}
		// a failed attempt is recorded too (and is not an alert)
		h.login("ev"+n, "wrong", reqOpt{ip: ipB, ua: chrome})
		if got := len(h.mail.to(email)); got != 2 {
			t.Fatalf("failed attempts must not send alerts: %d", got)
		}

		var evs []data.LoginEvent
		if err := db.Where("user_id = ?", u.ID).Order("id").Find(&evs).Error; err != nil {
			t.Fatal(err)
		}
		if len(evs) != 5 {
			t.Fatalf("events: %d", len(evs))
		}
		want := []struct{ nd, ok bool }{{true, true}, {false, true}, {true, true}, {true, true}, {false, false}}
		for i, w := range want {
			if evs[i].NewDevice != w.nd || evs[i].Success != w.ok || evs[i].Method != "password" {
				t.Fatalf("event %d = %+v", i, evs[i])
			}
		}
		if evs[0].IP != ipA || evs[0].UserAgent != chrome {
			t.Fatalf("event facts: %+v", evs[0])
		}

		code, e := h.do("GET", "/api/v1/users/me/security/events", nil, reqOpt{token: tok})
		if code != 200 || e.Code != 200 {
			t.Fatalf("events endpoint: %d %d", code, e.Code)
		}
		var list []map[string]interface{}
		if err := jsonUnmarshal(e.Data, &list); err != nil || len(list) != 5 {
			t.Fatalf("events list: %v %s", err, e.Data)
		}
		if list[0]["success"] != false || list[0]["ip"] != ipB || list[0]["method"] != "password" ||
			list[0]["newDevice"] != false || list[0]["userAgent"] == nil || list[0]["at"] == nil {
			t.Fatalf("newest event shape: %v", list[0])
		}
		// another user sees none of it
		n2 := h.seq()
		h.addUser("ev2"+n2, "ev2"+n2+"@example.test", "pw-events-2")
		tok2 := h.token(h.login("ev2"+n2, "pw-events-2", reqOpt{ip: h.ip(50)}))
		_, e2 := h.do("GET", "/api/v1/users/me/security/events", nil, reqOpt{token: tok2})
		var list2 []map[string]interface{}
		_ = jsonUnmarshal(e2.Data, &list2)
		if len(list2) != 1 {
			t.Fatalf("events leak between users: %d", len(list2))
		}
	})

	coreCase("login/mail-failure-and-no-smtp-never-block-login", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvLoginMaxFails, "50")
		t.Setenv(EnvLoginIPMaxFails, "500")
		h := newCoreHarness(t, db, coreOpts{mail: true})
		h.mail.err = fmt.Errorf("smtp down")
		n := h.seq()
		h.addUser("mf"+n, "mf"+n+"@example.test", "pw-mailfail-1")
		h.token(h.login("mf"+n, "pw-mailfail-1", reqOpt{ip: h.ip(60), ua: "A/1 (Linux)"}))
		h.token(h.login("mf"+n, "pw-mailfail-1", reqOpt{ip: h.ip(61), ua: "B/1 (Windows)"})) // alert fails, login must succeed

		h2 := newCoreHarness(t, db, coreOpts{}) // SMTP not configured
		n2 := h2.seq()
		h2.addUser("ns"+n2, "ns"+n2+"@example.test", "pw-nosmtp-12")
		h2.token(h2.login("ns"+n2, "pw-nosmtp-12", reqOpt{ip: h2.ip(1), ua: "A/1 (Linux)"}))
		h2.token(h2.login("ns"+n2, "pw-nosmtp-12", reqOpt{ip: h2.ip(2), ua: "B/1 (Windows)"}))
	})

	coreCase("login/demo-mode-keeps-no-history", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv("AI_PANEL_MODE", "demo")
		h := newCoreHarness(t, db, coreOpts{mail: true})
		n := h.seq()
		u := h.addUser("demo"+n, "demo"+n+"@example.test", "pw-demo-1234")
		h.token(h.login("demo"+n, "pw-demo-1234", reqOpt{ip: h.ip(80), ua: "A/1 (Linux)"}))
		h.token(h.login("demo"+n, "pw-demo-1234", reqOpt{ip: h.ip(81), ua: "B/1 (Windows)"}))
		if got := countRows(t, db, &data.LoginEvent{}, "user_id = ?", u.ID); got != 0 || len(h.mail.all()) != 0 {
			t.Fatalf("demo instance must not accumulate events/mail: %d events, %d mails", got, len(h.mail.all()))
		}
	})

	coreCase("login/client-ip-resolution", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvTrustedProxyHops, "1")
		h := newCoreHarness(t, db, coreOpts{})
		get := func(peer, xff string) string {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = peer + ":1"
			if xff != "" {
				r.Header.Set("X-Forwarded-For", xff)
			}
			return h.svc.clientIP(r)
		}
		if got := get("198.51.100.7", "1.2.3.4"); got != "198.51.100.7" {
			t.Fatalf("public peer: header must be ignored, got %s", got)
		}
		if got := get("10.0.0.5", "9.9.9.9, 1.2.3.4"); got != "1.2.3.4" {
			t.Fatalf("private peer: rightmost entry (appended by our proxy) expected, got %s", got)
		}
		if got := get("127.0.0.1", ""); got != "127.0.0.1" {
			t.Fatalf("no header: %s", got)
		}
		if got := get("10.0.0.5", "not-an-ip"); got != "10.0.0.5" {
			t.Fatalf("garbage header: %s", got)
		}
		if got := get("[::1]", "2001:db8::1"); got != "2001:db8::1" {
			t.Fatalf("ipv6: %s", got)
		}
		_ = http.StatusOK
	})
}
