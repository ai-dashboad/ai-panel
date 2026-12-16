package service

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	adminsvc "github.com/ai-dashboad/ai-panel/backend/app/admin/service"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"gorm.io/gorm"
)

// The login-failure recovery loop: locked / forgotten password -> administrator resets it -> user signs in
// with the one-time password -> is flagged to choose a new one -> flag cleared.
func init() {
	coreCase("admin-reset/loop", func(t *testing.T, db *gorm.DB, _ string) {
		t.Setenv(EnvLoginMaxFails, "3")
		h := newCoreHarness(t, db, coreOpts{})
		n := h.seq()
		admin := h.addUser("adm"+n, "adm"+n+"@example.test", "pw-admin-1")
		db.Model(&data.User{}).Where("id = ?", admin.ID).Update("role", "admin")
		victim := h.addUser("vic"+n, "vic"+n+"@example.test", "pw-victim-1")
		other := h.addUser("oth"+n, "oth"+n+"@example.test", "pw-other-1")

		am := http.NewServeMux()
		(&adminsvc.AdminService{DB: db}).RegisterRoutes(am)
		ah := mw.JWTOptional(h.jwt, h.db)(am)
		adminTok, _, _ := h.jwt.Issue(admin.ID, admin.Username, "admin")
		userTok, _, _ := h.jwt.Issue(other.ID, other.Username, "employee")
		reset := func(tok string, id int64, body string) (int, env) {
			t.Helper()
			h2 := h.h
			h.h = ah
			defer func() { h.h = h2 }()
			return h.do("POST", "/api/v1/admin/users/"+strconv.FormatInt(id, 10)+"/reset-password", body, reqOpt{token: tok})
		}

		// not an administrator / not signed in
		if _, e := reset(userTok, victim.ID, `{}`); e.Code == 200 {
			t.Fatal("non-admin must not reset passwords")
		}
		if _, e := reset("", victim.ID, `{}`); e.Code == 200 {
			t.Fatal("anonymous must not reset passwords")
		}
		// cannot target yourself, unknown user
		if _, e := reset(adminTok, admin.ID, `{}`); e.Code == 200 {
			t.Fatal("self reset must be refused")
		}
		if _, e := reset(adminTok, 999999999, `{}`); e.Code == 200 {
			t.Fatal("unknown user must be refused")
		}

		// the victim locks themselves out and has 2FA + a pending e-mail reset link
		for i := 0; i < 3; i++ {
			h.login(victim.Username, "wrong", reqOpt{ip: h.ip(5)})
		}
		if e := h.login(victim.Username, "pw-victim-1", reqOpt{ip: h.ip(6)}); e.Code == 200 {
			t.Fatal("account should be locked")
		}
		now := time.Now()
		db.Create(&data.UserTOTP{UserID: victim.ID, Secret: "x", Enabled: true, CreatedAt: now})
		db.Create(&data.RecoveryCode{UserID: victim.ID, CodeHash: "h1", CreatedAt: now})
		db.Create(&data.PasswordResetToken{UserID: victim.ID, TokenHash: "tok-" + n, ExpiresAt: now.Add(time.Hour), CreatedAt: now})

		// reset without touching 2FA
		code, e := reset(adminTok, victim.ID, `{}`)
		if code != 200 || e.Code != 200 {
			t.Fatalf("reset: %d %d %s", code, e.Code, e.Message)
		}
		res := e.obj(t)
		temp, _ := res["password"].(string)
		if len(temp) < 12 || res["mustChange"] != true || res["mfaReset"] != false {
			t.Fatalf("reset result: %s", e.Data)
		}
		if countRows(t, db, &data.PasswordResetToken{}, "user_id = ? AND used_at IS NULL", victim.ID) != 0 {
			t.Fatal("pending reset links must be voided")
		}
		if countRows(t, db, &data.UserTOTP{}, "user_id = ?", victim.ID) != 1 {
			t.Fatal("2FA must stay unless asked")
		}
		if e := h.login(victim.Username, "pw-victim-1", reqOpt{ip: h.ip(7)}); e.Code == 200 {
			t.Fatal("old password must stop working")
		}
		// the failed attempt above may count again; the lock itself was lifted, so one miss is not a lock
		if countRows(t, db, &data.LoginThrottle{}, "throttle_key = ? AND locked_until > ?", data.AcctThrottleKey(victim.Username), time.Now().Add(time.Minute)) != 0 {
			t.Fatal("lock must be lifted")
		}

		// a second reset gives a different password; reset 2FA this time
		_, e = reset(adminTok, victim.ID, `{"resetMfa":true}`)
		res = e.obj(t)
		temp2, _ := res["password"].(string)
		if temp2 == "" || temp2 == temp || res["mfaReset"] != true {
			t.Fatalf("second reset: %s", e.Data)
		}
		if countRows(t, db, &data.UserTOTP{}, "user_id = ?", victim.ID) != 0 || countRows(t, db, &data.RecoveryCode{}, "user_id = ?", victim.ID) != 0 {
			t.Fatal("2FA must be removed")
		}

		// sign in with the temporary password; the flag reaches the client
		le := h.login(victim.Username, temp2, reqOpt{ip: h.ip(8)})
		tok := h.token(le)
		user, _ := le.obj(t)["user"].(map[string]interface{})
		if user["mustChangePassword"] != true {
			t.Fatalf("login must report mustChangePassword: %v", user)
		}
		if _, me := h.do("GET", "/api/v1/users/me", nil, reqOpt{token: tok}); me.Code != 200 || me.obj(t)["mustChangePassword"] != true {
			t.Fatalf("/users/me must report the flag: %s", me.Data)
		}
		// keeping the temporary password is refused, a new one clears the flag
		if _, e := h.do("POST", "/api/v1/users/me/password", map[string]string{"oldPassword": temp2, "newPassword": temp2}, reqOpt{token: tok}); e.Code == 200 {
			t.Fatal("must not keep the temporary password")
		}
		if _, e := h.do("POST", "/api/v1/users/me/password", map[string]string{"oldPassword": temp2, "newPassword": "brand-new-pw-9"}, reqOpt{token: tok}); e.Code != 200 {
			t.Fatalf("change password: %d %s", e.Code, e.Message)
		}
		le = h.login(victim.Username, "brand-new-pw-9", reqOpt{ip: h.ip(9)})
		h.token(le)
		if user, _ := le.obj(t)["user"].(map[string]interface{}); user["mustChangePassword"] != false {
			t.Fatalf("flag must be cleared: %v", user)
		}
	})
}
