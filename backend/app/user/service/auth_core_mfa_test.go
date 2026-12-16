package service

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"gorm.io/gorm"
)

var recoveryRe = regexp.MustCompile(`^[A-HJ-NP-Z2-9]{4}(-[A-HJ-NP-Z2-9]{4}){3}$`)

// mfaUser is a user with TOTP enabled through the real HTTP endpoints.
type mfaUser struct {
	name, pw string
	id       int64
	secret   []byte
	secretT  string
	codes    []string
}

func (h *coreHarness) code(secret []byte, stepOffset int64) string {
	return totpAt(secret, h.clock.Now().Unix()/totpPeriod+stepOffset)
}

func (h *coreHarness) enrollTOTP(name, pw string, ip string) mfaUser {
	h.t.Helper()
	n := h.seq()
	name = name + n
	u := h.addUser(name, name+"@example.test", pw)
	tok := h.token(h.login(name, pw, reqOpt{ip: ip}))
	_, e := h.do("POST", "/api/v1/users/me/2fa/totp/setup", map[string]string{"password": pw}, reqOpt{token: tok, ip: ip})
	if e.Code != 200 {
		h.t.Fatalf("setup: %d %s", e.Code, e.Message)
	}
	secText, _ := e.obj(h.t)["secret"].(string)
	raw, err := b32.DecodeString(secText)
	if err != nil {
		h.t.Fatalf("secret not base32: %q", secText)
	}
	_, e = h.do("POST", "/api/v1/users/me/2fa/totp/enable", map[string]string{"code": h.code(raw, 0)}, reqOpt{token: tok, ip: ip})
	if e.Code != 200 {
		h.t.Fatalf("enable: %d %s", e.Code, e.Message)
	}
	var codes []string
	for _, c := range e.obj(h.t)["recoveryCodes"].([]interface{}) {
		codes = append(codes, c.(string))
	}
	h.clock.Advance(totpPeriod * time.Second) // the enable code is burnt; move on to the next step
	return mfaUser{name: name, pw: pw, id: u.ID, secret: raw, secretT: secText, codes: codes}
}

func (h *coreHarness) mfaLogin(u mfaUser, ip string) string {
	h.t.Helper()
	e := h.login(u.name, u.pw, reqOpt{ip: ip})
	if e.Code != 200 {
		h.t.Fatalf("password stage: %d %s", e.Code, e.Message)
	}
	d := e.obj(h.t)
	if d["mfaRequired"] != true || d["token"] != nil {
		h.t.Fatalf("expected an MFA challenge without a session: %s", e.Data)
	}
	tok, _ := d["mfaToken"].(string)
	if tok == "" {
		h.t.Fatal("no mfaToken")
	}
	return tok
}

func (h *coreHarness) verify(mfaToken string, body map[string]string, ip string) env {
	h.t.Helper()
	body["mfaToken"] = mfaToken
	_, e := h.do("POST", "/api/v1/auth/mfa/verify", body, reqOpt{ip: ip})
	return e
}

func init() {
	coreCase("mfa/full-flow", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv("AI_PANEL_SECRET_KEY", "core-test-secret-key-material-0123456789")
		t.Setenv(EnvLoginMaxFails, "50")
		t.Setenv(EnvLoginIPMaxFails, "500")
		h := newCoreHarness(t, db, coreOpts{})
		ip := h.ip(1)
		n := h.seq()
		name, pw := "mfa"+n, "pw-mfa-flow-1"
		u := h.addUser(name, name+"@example.test", pw)
		tok := h.token(h.login(name, pw, reqOpt{ip: ip}))
		sec := func() map[string]interface{} {
			_, e := h.do("GET", "/api/v1/users/me/security", nil, reqOpt{token: tok, ip: ip})
			if e.Code != 200 {
				t.Fatalf("security: %d", e.Code)
			}
			return e.obj(t)
		}
		if s := sec(); s["totpEnabled"] != false || s["hasPassword"] != true || s["recoveryCodesRemaining"] != float64(0) ||
			s["passkeys"] == nil || s["oauth"] == nil {
			t.Fatalf("initial security: %v", s)
		}

		// setup needs the password
		if _, e := h.do("POST", "/api/v1/users/me/2fa/totp/setup", map[string]string{"password": "wrong"}, reqOpt{token: tok, ip: ip}); e.Code != 401 {
			t.Fatalf("setup with wrong password: %d", e.Code)
		}
		_, e := h.do("POST", "/api/v1/users/me/2fa/totp/setup", map[string]string{"password": pw}, reqOpt{token: tok, ip: ip})
		if e.Code != 200 {
			t.Fatalf("setup: %d %s", e.Code, e.Message)
		}
		d := e.obj(t)
		secText, _ := d["secret"].(string)
		url, _ := d["otpauthUrl"].(string)
		raw, err := b32.DecodeString(secText)
		if err != nil || len(raw) != 20 {
			t.Fatalf("secret %q", secText)
		}
		if !contains(url, "otpauth://totp/", "secret="+secText, "digits=6", "period=30", "algorithm=SHA1", "issuer=AI+Panel") {
			t.Fatalf("otpauth url %q", url)
		}
		// at rest: sealed, and not recoverable from the row
		var row data.UserTOTP
		if err := db.Where("user_id = ?", u.ID).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(row.Secret, "enc:v1:") || strings.Contains(row.Secret, secText) || row.Enabled {
			t.Fatalf("TOTP secret must be sealed and pending: %q enabled=%v", row.Secret, row.Enabled)
		}
		if s := sec(); s["totpEnabled"] != false {
			t.Fatalf("pending setup must not count as enabled: %v", s)
		}
		// pending TOTP does not change sign-in yet
		h.token(h.login(name, pw, reqOpt{ip: ip}))

		// enable: a wrong code is refused, the right one returns the recovery codes once
		if _, e := h.do("POST", "/api/v1/users/me/2fa/totp/enable", map[string]string{"code": "000000"}, reqOpt{token: tok, ip: ip}); e.Code != 401 {
			t.Fatalf("enable wrong code: %d", e.Code)
		}
		_, e = h.do("POST", "/api/v1/users/me/2fa/totp/enable", map[string]string{"code": h.code(raw, 0)}, reqOpt{token: tok, ip: ip})
		if e.Code != 200 {
			t.Fatalf("enable: %d %s", e.Code, e.Message)
		}
		var codes []string
		for _, c := range e.obj(t)["recoveryCodes"].([]interface{}) {
			codes = append(codes, c.(string))
		}
		seen := map[string]bool{}
		for _, c := range codes {
			if !recoveryRe.MatchString(c) || seen[c] {
				t.Fatalf("bad or duplicate recovery code %q", c)
			}
			seen[c] = true
		}
		if len(codes) != 10 {
			t.Fatalf("expected 10 recovery codes, got %d", len(codes))
		}
		var rows []data.RecoveryCode
		db.Where("user_id = ?", u.ID).Find(&rows)
		if len(rows) != 10 {
			t.Fatalf("stored recovery codes: %d", len(rows))
		}
		for _, r := range rows {
			if seen[r.CodeHash] || len(r.CodeHash) != 64 || r.UsedAt != nil {
				t.Fatalf("recovery codes must be stored hashed: %+v", r)
			}
		}
		if s := sec(); s["totpEnabled"] != true || s["recoveryCodesRemaining"] != float64(10) {
			t.Fatalf("security after enable: %v", s)
		}
		if _, e := h.do("POST", "/api/v1/users/me/2fa/totp/setup", map[string]string{"password": pw}, reqOpt{token: tok, ip: ip}); e.Code != 409 {
			t.Fatalf("setup while enabled: %d", e.Code)
		}
		h.clock.Advance(totpPeriod * time.Second)

		// ---- sign-in with the second factor ----
		mfaTok := h.mfaLogin(mfaUser{name: name, pw: pw}, ip)

		// the mfaToken is NOT a session: every authenticated endpoint refuses it
		for _, p := range []struct{ m, path string }{
			{"GET", "/api/v1/users/me"}, {"GET", "/api/v1/users/me/security"},
			{"GET", "/api/v1/users/me/security/events"}, {"GET", "/api/v1/users/me/plan"},
			{"POST", "/api/v1/users/me/2fa/totp/disable"},
		} {
			code, e := h.do(p.m, p.path, "{}", reqOpt{token: mfaTok, ip: ip})
			if code != http.StatusUnauthorized || e.Code != 401 {
				t.Fatalf("%s %s with an mfaToken: http=%d code=%d (must be 401)", p.m, p.path, code, e.Code)
			}
		}
		// ...and a session token is not an mfaToken
		if e := h.verify(tok, map[string]string{"code": h.code(raw, 0)}, ip); e.Code != 401 {
			t.Fatalf("session token as mfaToken: %d", e.Code)
		}
		if e := h.verify("garbage", map[string]string{"code": h.code(raw, 0)}, ip); e.Code != 401 {
			t.Fatalf("garbage mfaToken: %d", e.Code)
		}
		if e := h.verify(mfaTok, map[string]string{}, ip); e.Code != 400 {
			t.Fatalf("no code: %d", e.Code)
		}
		if e := h.verify(mfaTok, map[string]string{"code": "123456"}, ip); e.Code != 401 {
			t.Fatalf("wrong code: %d", e.Code)
		}
		good := h.code(raw, 0)
		e = h.verify(mfaTok, map[string]string{"code": good}, ip)
		if e.Code != 200 {
			t.Fatalf("verify: %d %s", e.Code, e.Message)
		}
		sess := h.token(e)
		if _, me := h.do("GET", "/api/v1/users/me", nil, reqOpt{token: sess}); me.Code != 200 {
			t.Fatalf("session from MFA must work: %d", me.Code)
		}
		if got := countRows(t, db, &data.LoginEvent{}, "user_id = ? AND method = ? AND success = ?", u.ID, "mfa", true); got != 1 {
			t.Fatalf("mfa login event: %d", got)
		}
		// replay of the same code is refused
		mfaTok2 := h.mfaLogin(mfaUser{name: name, pw: pw}, ip)
		if e := h.verify(mfaTok2, map[string]string{"code": good}, ip); e.Code != 401 {
			t.Fatalf("TOTP code replay must fail: %d", e.Code)
		}
		h.clock.Advance(totpPeriod * time.Second)
		if e := h.verify(mfaTok2, map[string]string{"code": h.code(raw, 0)}, ip); e.Code != 200 {
			t.Fatalf("next step must work: %d", e.Code)
		}

		// ---- recovery codes: single use, forgiving format ----
		mfaTok3 := h.mfaLogin(mfaUser{name: name, pw: pw}, ip)
		rc := codes[0]
		if e := h.verify(mfaTok3, map[string]string{"recoveryCode": strings.ToLower(strings.ReplaceAll(rc, "-", ""))}, ip); e.Code != 200 {
			t.Fatalf("recovery code: %d %s", e.Code, e.Message)
		}
		if e := h.verify(mfaTok3, map[string]string{"recoveryCode": rc}, ip); e.Code != 401 {
			t.Fatalf("recovery code reuse must fail: %d", e.Code)
		}
		if s := sec(); s["recoveryCodesRemaining"] != float64(9) {
			t.Fatalf("remaining: %v", s)
		}

		// ---- regenerate (needs password and a current code) ----
		h.clock.Advance(totpPeriod * time.Second)
		if _, e := h.do("POST", "/api/v1/users/me/2fa/recovery-codes/regenerate", map[string]string{"password": "bad", "code": h.code(raw, 0)}, reqOpt{token: tok, ip: ip}); e.Code != 401 {
			t.Fatalf("regenerate wrong password: %d", e.Code)
		}
		_, e = h.do("POST", "/api/v1/users/me/2fa/recovery-codes/regenerate", map[string]string{"password": pw, "code": h.code(raw, 0)}, reqOpt{token: tok, ip: ip})
		if e.Code != 200 || len(e.obj(t)["recoveryCodes"].([]interface{})) != 10 {
			t.Fatalf("regenerate: %d %s", e.Code, e.Data)
		}
		mfaTok4 := h.mfaLogin(mfaUser{name: name, pw: pw}, ip)
		if e := h.verify(mfaTok4, map[string]string{"recoveryCode": codes[1]}, ip); e.Code != 401 {
			t.Fatalf("old recovery codes must be dead after regeneration: %d", e.Code)
		}

		// ---- disable ----
		h.clock.Advance(totpPeriod * time.Second)
		if _, e := h.do("POST", "/api/v1/users/me/2fa/totp/disable", map[string]string{"password": pw, "code": "111111"}, reqOpt{token: tok, ip: ip}); e.Code != 401 {
			t.Fatalf("disable wrong code: %d", e.Code)
		}
		if _, e := h.do("POST", "/api/v1/users/me/2fa/totp/disable", map[string]string{"password": "bad", "code": h.code(raw, 0)}, reqOpt{token: tok, ip: ip}); e.Code != 401 {
			t.Fatalf("disable wrong password: %d", e.Code)
		}
		_, e = h.do("POST", "/api/v1/users/me/2fa/totp/disable", map[string]string{"password": pw, "code": h.code(raw, 0)}, reqOpt{token: tok, ip: ip})
		if e.Code != 200 {
			t.Fatalf("disable: %d %s", e.Code, e.Message)
		}
		tok = h.token(e) // disable bumps token_version and returns a fresh session
		if s := sec(); s["totpEnabled"] != false || s["recoveryCodesRemaining"] != float64(0) {
			t.Fatalf("after disable: %v", s)
		}
		if countRows(t, db, &data.UserTOTP{}, "user_id = ?", u.ID)+countRows(t, db, &data.RecoveryCode{}, "user_id = ?", u.ID) != 0 {
			t.Fatal("disable must delete the secret and the recovery codes")
		}
		h.token(h.login(name, pw, reqOpt{ip: ip})) // plain session again
		// a stale mfaToken cannot be redeemed once 2FA is off
		if e := h.verify(mfaTok4, map[string]string{"code": h.code(raw, 0)}, ip); e.Code != 401 {
			t.Fatalf("verify after disable: %d", e.Code)
		}
	})

	coreCase("mfa/wrong-codes-lock-like-passwords", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvLoginMaxFails, "3")
		t.Setenv(EnvLoginIPMaxFails, "500")
		h := newCoreHarness(t, db, coreOpts{})
		ip := h.ip(2)
		u := h.enrollTOTP("mfalock", "pw-mfa-lock-1", ip)
		mfaTok := h.mfaLogin(u, ip)
		var codes []int
		for i := 0; i < 3; i++ {
			codes = append(codes, h.verify(mfaTok, map[string]string{"code": "000000"}, ip).Code)
		}
		if fmt.Sprint(codes) != "[401 401 429]" {
			t.Fatalf("wrong codes must count toward the throttle: %v", codes)
		}
		e := h.verify(mfaTok, map[string]string{"code": h.code(u.secret, 0)}, ip)
		if e.Code != 429 || h.retryAfter(e) < 1 {
			t.Fatalf("right code while locked must be refused: %d", e.Code)
		}
		// same lock as password login for that account
		if e := h.login(u.name, u.pw, reqOpt{ip: h.ip(3)}); e.Code != 429 {
			t.Fatalf("password login shares the lock: %d", e.Code)
		}
		// a recovery code is no way around it
		if e := h.verify(mfaTok, map[string]string{"recoveryCode": u.codes[0]}, ip); e.Code != 429 {
			t.Fatalf("recovery code while locked: %d", e.Code)
		}
		h.clock.Advance(901 * time.Second)
		mfaTok = h.mfaLogin(u, ip)
		if e := h.verify(mfaTok, map[string]string{"code": h.code(u.secret, 0)}, ip); e.Code != 200 {
			t.Fatalf("after the lock: %d", e.Code)
		}
	})

	coreCase("mfa/password-holder-cannot-reset-code-guess-counter", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvLoginMaxFails, "3")
		t.Setenv(EnvLoginIPMaxFails, "500")
		h := newCoreHarness(t, db, coreOpts{})
		ip := h.ip(4)
		u := h.enrollTOTP("mfareset", "pw-mfa-reset-1", ip)
		for i := 0; i < 2; i++ {
			h.verify(h.mfaLogin(u, ip), map[string]string{"code": "000000"}, ip)
		}
		// logging in again with the correct password must not clear the two failures
		tok := h.mfaLogin(u, ip)
		if e := h.verify(tok, map[string]string{"code": "000000"}, ip); e.Code != 429 {
			t.Fatalf("third wrong code overall must lock, got %d", e.Code)
		}
	})

	coreCase("mfa/reauth-lock-protects-session-thieves", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvLoginMaxFails, "3")
		t.Setenv(EnvLoginIPMaxFails, "500")
		h := newCoreHarness(t, db, coreOpts{})
		ip := h.ip(5)
		n := h.seq()
		h.addUser("reauth"+n, "reauth"+n+"@example.test", "pw-reauth-123")
		tok := h.token(h.login("reauth"+n, "pw-reauth-123", reqOpt{ip: ip}))
		var codes []int
		for i := 0; i < 3; i++ {
			_, e := h.do("POST", "/api/v1/users/me/2fa/totp/setup", map[string]string{"password": "guess"}, reqOpt{token: tok, ip: ip})
			codes = append(codes, e.Code)
		}
		if fmt.Sprint(codes) != "[401 401 429]" {
			t.Fatalf("password guessing through setup must lock: %v", codes)
		}
		if _, e := h.do("POST", "/api/v1/users/me/2fa/totp/setup", map[string]string{"password": "pw-reauth-123"}, reqOpt{token: tok, ip: ip}); e.Code != 429 {
			t.Fatalf("right password while locked: %d", e.Code)
		}
		// the owner can still sign in: separate counter
		h.token(h.login("reauth"+n, "pw-reauth-123", reqOpt{ip: h.ip(6)}))
	})

	coreCase("mfa/anonymous-and-authenticated-boundaries", func(t *testing.T, db *gorm.DB, _ string) {
		h := newCoreHarness(t, db, coreOpts{})
		for _, p := range []struct{ m, path string }{
			{"GET", "/api/v1/users/me/security"}, {"GET", "/api/v1/users/me/security/events"},
			{"POST", "/api/v1/users/me/2fa/totp/setup"}, {"POST", "/api/v1/users/me/2fa/totp/enable"},
			{"POST", "/api/v1/users/me/2fa/totp/disable"}, {"POST", "/api/v1/users/me/2fa/recovery-codes/regenerate"},
		} {
			code, e := h.do(p.m, p.path, "{}", reqOpt{})
			if code != 401 || e.Code != 401 {
				t.Fatalf("%s %s anonymous: http=%d code=%d", p.m, p.path, code, e.Code)
			}
		}
		// enable without setup / disable without 2FA are parameter errors, not crashes
		n := h.seq()
		h.addUser("bnd"+n, "bnd"+n+"@example.test", "pw-boundary-1")
		tok := h.token(h.login("bnd"+n, "pw-boundary-1", reqOpt{}))
		if _, e := h.do("POST", "/api/v1/users/me/2fa/totp/enable", map[string]string{"code": "123456"}, reqOpt{token: tok}); e.Code != 400 {
			t.Fatalf("enable before setup: %d", e.Code)
		}
		if _, e := h.do("POST", "/api/v1/users/me/2fa/totp/disable", map[string]string{"password": "pw-boundary-1", "code": "123456"}, reqOpt{token: tok}); e.Code != 400 {
			t.Fatalf("disable when off: %d", e.Code)
		}
		if _, e := h.do("POST", "/api/v1/users/me/2fa/recovery-codes/regenerate", map[string]string{"password": "pw-boundary-1", "code": "123456"}, reqOpt{token: tok}); e.Code != 400 {
			t.Fatalf("regenerate when off: %d", e.Code)
		}
	})

	coreCase("mfa/passwordless-account-and-alt-hooks", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvLoginMaxFails, "3")
		t.Setenv(EnvLoginIPMaxFails, "500")
		h := newCoreHarness(t, db, coreOpts{})
		ip := h.ip(7)
		n := h.seq()
		u := data.User{Username: "oauthy" + n, Email: "oauthy" + n + "@example.test", PasswordHash: unusablePasswordPrefix + "random",
			Role: "employee", Status: 1, CreatedAt: time.Now(), UpdatedAt: time.Now()}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		if e := h.login(u.Username, unusablePasswordPrefix+"random", reqOpt{ip: ip}); e.Code != 401 {
			t.Fatalf("placeholder hash must never log in: %d", e.Code)
		}
		tok, _, _ := h.jwt.Issue(u.ID, u.Username, "employee") // as finishLogin would after OAuth
		_, e := h.do("GET", "/api/v1/users/me/security", nil, reqOpt{token: tok, ip: ip})
		if e.obj(t)["hasPassword"] != false {
			t.Fatalf("hasPassword: %v", e.obj(t))
		}
		// no password to ask for: the session is the proof
		_, e = h.do("POST", "/api/v1/users/me/2fa/totp/setup", map[string]string{}, reqOpt{token: tok, ip: ip})
		if e.Code != 200 {
			t.Fatalf("setup without password: %d %s", e.Code, e.Message)
		}
		raw, _ := b32.DecodeString(e.obj(t)["secret"].(string))
		if _, e := h.do("POST", "/api/v1/users/me/2fa/totp/enable", map[string]string{"code": h.code(raw, 0)}, reqOpt{token: tok, ip: ip}); e.Code != 200 {
			t.Fatalf("enable: %d", e.Code)
		}
		h.clock.Advance(totpPeriod * time.Second)

		// hook used by OAuth sign-in: challenge with a token that /auth/mfa/verify accepts
		mfaTok, required, err := h.svc.oauthMFAChallenge(u.ID)
		if err != nil || !required || mfaTok == "" {
			t.Fatalf("oauthMFAChallenge: %q %v %v", mfaTok, required, err)
		}
		if _, req, _ := h.svc.oauthMFAChallenge(u.ID + 12345); req {
			t.Fatal("no challenge for an account without TOTP")
		}
		// hook used by passkey deletion for password-less accounts
		if en, ok := h.svc.verifyReauthTOTP(u.ID, "000000"); !en || ok {
			t.Fatalf("wrong code: enabled=%v ok=%v", en, ok)
		}
		if en, ok := h.svc.verifyReauthTOTP(u.ID, h.code(raw, 0)); !en || !ok {
			t.Fatalf("right code: enabled=%v ok=%v", en, ok)
		}
		if en, ok := h.svc.verifyReauthTOTP(u.ID+999999, "000000"); en || ok {
			t.Fatalf("no TOTP: enabled=%v ok=%v", en, ok)
		}
		h.clock.Advance(totpPeriod * time.Second)
		if e := h.verify(mfaTok, map[string]string{"code": h.code(raw, 0)}, ip); e.Code != 200 {
			t.Fatalf("OAuth mfaToken through verify: %d %s", e.Code, e.Message)
		}
		// repeated wrong re-auth codes lock the hook (like a password would)
		for i := 0; i < 3; i++ {
			h.svc.verifyReauthTOTP(u.ID, "000000")
		}
		if _, ok := h.svc.verifyReauthTOTP(u.ID, h.code(raw, 1)); ok {
			t.Fatal("locked re-auth must refuse a valid code")
		}
	})
}
