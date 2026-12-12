package service

import (
	"encoding/json"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"gorm.io/gorm"
)

// registerPasskey runs the full authenticated registration ceremony and returns the DB id.
func (e *altEnv) registerPasskey(u data.User, a *softAuth, name string) (id int64, resp altResp) {
	e.t.Helper()
	begin := e.do("POST", "/api/v1/users/me/passkeys/register/begin", map[string]any{"name": name}, e.token(u))
	if begin.Code != 200 {
		return 0, begin
	}
	cred := a.create(optsOf(begin.Data))
	resp = e.do("POST", "/api/v1/users/me/passkeys/register/finish", map[string]any{
		"sessionId": begin.Data["sessionId"], "name": name, "credential": json.RawMessage(cred),
	}, e.token(u))
	if resp.Code == 200 {
		id = int64(resp.Data["id"].(float64))
	}
	return id, resp
}

func (e *altEnv) loginBegin(username string) altResp {
	body := map[string]any{}
	if username != "" {
		body["usernameOrEmail"] = username
	}
	return e.do("POST", "/api/v1/auth/passkey/login/begin", body, "")
}

func (e *altEnv) loginFinish(sessionID any, cred []byte) altResp {
	return e.do("POST", "/api/v1/auth/passkey/login/finish", map[string]any{
		"sessionId": sessionID, "credential": json.RawMessage(cred),
	}, "")
}

func TestAltPasskeys(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		e := altNewEnv(t, db)

		t.Run("capability", func(t *testing.T) {
			t.Setenv("AI_PANEL_PUBLIC_URL", "")
			if pk, _, _ := e.svc.altCapabilities(); pk {
				t.Fatal("passkey must be off without AI_PANEL_PUBLIC_URL")
			}
			t.Setenv("AI_PANEL_PUBLIC_URL", "http://ai.example.com")
			if pk, _, _ := e.svc.altCapabilities(); pk {
				t.Fatal("passkey must be off for plain http on a real domain")
			}
			t.Setenv("AI_PANEL_PUBLIC_URL", "http://localhost:3000")
			if pk, _, _ := e.svc.altCapabilities(); !pk {
				t.Fatal("localhost http is allowed for development")
			}
			t.Setenv("AI_PANEL_PUBLIC_URL", altTestOrigin)
			if pk, _, _ := e.svc.altCapabilities(); !pk {
				t.Fatal("https public url must enable passkeys")
			}
			t.Setenv("AI_PANEL_PUBLIC_URL", "")
			if r := e.loginBegin(""); r.Code != 503 {
				t.Fatalf("begin without public url = %d, want 503", r.Code)
			}
		})

		t.Run("register_and_discoverable_login", func(t *testing.T) {
			u := e.mkUser("pk_alice", "correct-horse")
			a := newSoftAuth(t)
			id, resp := e.registerPasskey(u, a, "MacBook")
			if resp.Code != 200 || id == 0 {
				t.Fatalf("register: %+v", resp)
			}
			list := e.svc.listPasskeys(u.ID)
			if len(list) != 1 || list[0]["name"] != "MacBook" || list[0]["lastUsedAt"] != nil {
				t.Fatalf("listPasskeys: %+v", list)
			}

			begin := e.loginBegin("")
			if begin.Code != 200 {
				t.Fatalf("begin: %+v", begin)
			}
			pk := optsOf(begin.Data)["publicKey"].(map[string]any)
			if _, has := pk["allowCredentials"]; has && len(pk["allowCredentials"].([]any)) > 0 {
				t.Fatalf("discoverable options must not list credentials")
			}
			fin := e.loginFinish(begin.Data["sessionId"], a.assert(optsOf(begin.Data), 1, true))
			if fin.Code != 200 || str(fin.Data, "token") == "" {
				t.Fatalf("login finish: %+v", fin)
			}
			claims, err := e.jwt.Parse(str(fin.Data, "token"))
			if err != nil || claims.UserID != u.ID {
				t.Fatalf("token does not belong to the passkey owner: %v %+v", err, claims)
			}
			if user, _ := fin.Data["user"].(map[string]any); user["username"] != "pk_alice" {
				t.Fatalf("user payload: %+v", fin.Data["user"])
			}
			if list := e.svc.listPasskeys(u.ID); list[0]["lastUsedAt"] == nil {
				t.Fatal("lastUsedAt not updated")
			}
		})

		t.Run("username_login_lists_credential", func(t *testing.T) {
			u := e.mkUser("pk_bob", "pw-bob-123")
			a := newSoftAuth(t)
			if _, r := e.registerPasskey(u, a, "Phone"); r.Code != 200 {
				t.Fatalf("register: %+v", r)
			}
			begin := e.loginBegin("pk_bob")
			allow := optsOf(begin.Data)["publicKey"].(map[string]any)["allowCredentials"].([]any)
			if len(allow) != 1 || allow[0].(map[string]any)["id"] != b64u(a.credID) {
				t.Fatalf("allowCredentials: %+v", allow)
			}
			// the same works by e-mail, and without a user handle in the response
			begin = e.loginBegin("pk_bob@example.com")
			fin := e.loginFinish(begin.Data["sessionId"], a.assert(optsOf(begin.Data), 1, false))
			if fin.Code != 200 || str(fin.Data, "token") == "" {
				t.Fatalf("finish: %+v", fin)
			}
		})

		t.Run("challenge_is_single_use", func(t *testing.T) {
			u := e.mkUser("pk_carol", "pw-carol-1")
			a := newSoftAuth(t)
			e.registerPasskey(u, a, "k")
			begin := e.loginBegin("")
			cred := a.assert(optsOf(begin.Data), 1, true)
			if r := e.loginFinish(begin.Data["sessionId"], cred); r.Code != 200 {
				t.Fatalf("first finish: %+v", r)
			}
			r := e.loginFinish(begin.Data["sessionId"], cred)
			if r.Code == 200 || str(r.Data, "token") != "" {
				t.Fatalf("replayed challenge accepted: %+v", r)
			}
			// a failed attempt also burns the session
			begin = e.loginBegin("")
			bad := a.assert(optsOf(begin.Data), 2, true)
			var m map[string]any
			_ = json.Unmarshal(bad, &m)
			m["response"].(map[string]any)["signature"] = b64u([]byte("not a signature"))
			badJSON, _ := json.Marshal(m)
			if r := e.loginFinish(begin.Data["sessionId"], badJSON); r.Code != 401 {
				t.Fatalf("tampered signature = %d, want 401", r.Code)
			}
			if r := e.loginFinish(begin.Data["sessionId"], a.assert(optsOf(begin.Data), 2, true)); r.Code == 200 {
				t.Fatal("session survived a failed attempt")
			}
		})

		t.Run("challenge_expires_after_5_minutes", func(t *testing.T) {
			u := e.mkUser("pk_dave", "pw-dave-12")
			a := newSoftAuth(t)
			e.registerPasskey(u, a, "k")
			begin := e.loginBegin("")
			if err := db.Model(&data.AuthChallenge{}).Where("token_hash = ?", hashToken(begin.Data["sessionId"].(string))).
				Update("expires_at", time.Now().Add(-time.Second)).Error; err != nil {
				t.Fatal(err)
			}
			if r := e.loginFinish(begin.Data["sessionId"], a.assert(optsOf(begin.Data), 1, true)); r.Code == 200 {
				t.Fatalf("expired challenge accepted: %+v", r)
			}
			if r := e.loginFinish("does-not-exist", a.assert(optsOf(begin.Data), 1, true)); r.Code == 200 {
				t.Fatal("unknown session accepted")
			}
		})

		t.Run("counter_rollback_is_rejected", func(t *testing.T) {
			u := e.mkUser("pk_erin", "pw-erin-12")
			a := newSoftAuth(t)
			e.registerPasskey(u, a, "k")
			login := func(counter uint32) altResp {
				b := e.loginBegin("")
				return e.loginFinish(b.Data["sessionId"], a.assert(optsOf(b.Data), counter, true))
			}
			if r := login(5); r.Code != 200 {
				t.Fatalf("counter 5: %+v", r)
			}
			if r := login(3); r.Code != 401 {
				t.Fatalf("rolled-back counter accepted: %+v", r)
			}
			if r := login(5); r.Code != 401 {
				t.Fatalf("equal counter accepted: %+v", r)
			}
			var row data.PasskeyCredential
			db.Where("user_id = ?", u.ID).First(&row)
			if row.SignCount != 5 {
				t.Fatalf("counter advanced by a rejected assertion: %d", row.SignCount)
			}
			if r := login(6); r.Code != 200 {
				t.Fatalf("counter 6 after rollback attempts: %+v", r)
			}
		})

		t.Run("zero_counter_authenticators_work", func(t *testing.T) {
			u := e.mkUser("pk_zed", "pw-zed-123")
			a := newSoftAuth(t) // counter stays 0 (e.g. synced passkeys)
			e.registerPasskey(u, a, "icloud")
			for i := 0; i < 2; i++ {
				b := e.loginBegin("")
				if r := e.loginFinish(b.Data["sessionId"], a.assert(optsOf(b.Data), 0, true)); r.Code != 200 {
					t.Fatalf("login %d with counter 0: %+v", i, r)
				}
			}
		})

		t.Run("unknown_user_is_indistinguishable", func(t *testing.T) {
			u := e.mkUser("pk_nopasskey", "pw-nopk-12")
			_ = u
			real := e.mkUser("pk_frank", "pw-frank-1")
			a := newSoftAuth(t)
			e.registerPasskey(real, a, "k")
			shape := func(name string) (int, bool) {
				b := e.loginBegin(name)
				if b.Code != 200 {
					t.Fatalf("begin %q: %+v", name, b)
				}
				allow, _ := optsOf(b.Data)["publicKey"].(map[string]any)["allowCredentials"].([]any)
				return len(allow), b.Data["sessionId"] != ""
			}
			n1, _ := shape("pk_frank")
			n2, _ := shape("no_such_user_zzz")
			n3, _ := shape("pk_nopasskey")
			if n1 != 1 || n2 != 1 || n3 != 1 {
				t.Fatalf("allowCredentials sizes differ: %d %d %d", n1, n2, n3)
			}
			// decoy ids are stable per name
			id := func(name string) any {
				b := e.loginBegin(name)
				return optsOf(b.Data)["publicKey"].(map[string]any)["allowCredentials"].([]any)[0].(map[string]any)["id"]
			}
			if id("no_such_user_zzz") != id("no_such_user_zzz") || id("no_such_user_zzz") == id("other_unknown") {
				t.Fatal("decoy credential ids must be stable per name and differ between names")
			}
			// finishing a decoy session never logs in
			b := e.loginBegin("no_such_user_zzz")
			if r := e.loginFinish(b.Data["sessionId"], a.assert(optsOf(b.Data), 9, true)); r.Code != 401 {
				t.Fatalf("decoy session finish = %d, want 401", r.Code)
			}
		})

		t.Run("credential_of_another_user_cannot_use_my_session", func(t *testing.T) {
			victim := e.mkUser("pk_victim", "pw-victim-1")
			attacker := e.mkUser("pk_attacker", "pw-attack-1")
			va, aa := newSoftAuth(t), newSoftAuth(t)
			e.registerPasskey(victim, va, "v")
			e.registerPasskey(attacker, aa, "a")
			// named session for the victim answered with the attacker's authenticator
			b := e.loginBegin("pk_victim")
			if r := e.loginFinish(b.Data["sessionId"], aa.assert(optsOf(b.Data), 1, true)); r.Code == 200 {
				t.Fatalf("login as victim with attacker credential: %+v", r)
			}
			// discoverable session answered with a swapped user handle
			b = e.loginBegin("")
			cred := aa.assert(optsOf(b.Data), 2, false)
			var m map[string]any
			_ = json.Unmarshal(cred, &m)
			m["response"].(map[string]any)["userHandle"] = b64u(va.userHandle)
			swapped, _ := json.Marshal(m)
			if r := e.loginFinish(b.Data["sessionId"], swapped); r.Code == 200 {
				t.Fatalf("user-handle swap accepted: %+v", r)
			}
		})

		t.Run("register_session_is_bound_to_user", func(t *testing.T) {
			u1 := e.mkUser("pk_u1", "pw-user1-12")
			u2 := e.mkUser("pk_u2", "pw-user2-12")
			a := newSoftAuth(t)
			begin := e.do("POST", "/api/v1/users/me/passkeys/register/begin", map[string]any{}, e.token(u1))
			cred := a.create(optsOf(begin.Data))
			r := e.do("POST", "/api/v1/users/me/passkeys/register/finish", map[string]any{
				"sessionId": begin.Data["sessionId"], "credential": json.RawMessage(cred),
			}, e.token(u2))
			if r.Code == 200 {
				t.Fatalf("another user finished my registration: %+v", r)
			}
			// the session is burnt: even the owner cannot reuse it now
			r = e.do("POST", "/api/v1/users/me/passkeys/register/finish", map[string]any{
				"sessionId": begin.Data["sessionId"], "credential": json.RawMessage(cred),
			}, e.token(u1))
			if r.Code == 200 {
				t.Fatal("consumed registration session reused")
			}
			// anonymous callers are rejected outright
			if r := e.do("POST", "/api/v1/users/me/passkeys/register/begin", map[string]any{}, ""); r.HTTP != 401 {
				t.Fatalf("anonymous register/begin = %d", r.HTTP)
			}
		})

		t.Run("duplicate_credential_rejected_and_exclusions", func(t *testing.T) {
			u := e.mkUser("pk_gina", "pw-gina-123")
			a := newSoftAuth(t)
			if _, r := e.registerPasskey(u, a, "one"); r.Code != 200 {
				t.Fatal(r)
			}
			begin := e.do("POST", "/api/v1/users/me/passkeys/register/begin", map[string]any{}, e.token(u))
			ex := optsOf(begin.Data)["publicKey"].(map[string]any)["excludeCredentials"].([]any)
			if len(ex) != 1 {
				t.Fatalf("existing credential must be excluded: %+v", ex)
			}
			// same authenticator again is refused by the unique credential id
			cred := a.create(optsOf(begin.Data))
			r := e.do("POST", "/api/v1/users/me/passkeys/register/finish", map[string]any{
				"sessionId": begin.Data["sessionId"], "credential": json.RawMessage(cred),
			}, e.token(u))
			if r.Code != 409 {
				t.Fatalf("duplicate credential = %+v", r)
			}
			// the second passkey of a user reuses the same user handle
			a2 := newSoftAuth(t)
			if _, r := e.registerPasskey(u, a2, "two"); r.Code != 200 {
				t.Fatal(r)
			}
			if string(a.userHandle) != string(a2.userHandle) {
				t.Fatal("user handle must be stable per user")
			}
		})

		t.Run("delete_requires_password", func(t *testing.T) {
			u := e.mkUser("pk_hank", "right-password")
			other := e.mkUser("pk_ivy", "ivy-password")
			a := newSoftAuth(t)
			id, _ := e.registerPasskey(u, a, "k")
			path := "/api/v1/users/me/passkeys/" + strconv.FormatInt(id, 10)
			if r := e.do("DELETE", path, map[string]any{}, e.token(u)); r.Code != 401 {
				t.Fatalf("no password = %+v", r)
			}
			if r := e.do("DELETE", path, map[string]any{"password": "wrong"}, e.token(u)); r.Code != 401 {
				t.Fatalf("wrong password = %+v", r)
			}
			if r := e.do("DELETE", path, map[string]any{"password": "ivy-password"}, e.token(other)); r.Code != 404 {
				t.Fatalf("deleting someone else's passkey = %+v", r)
			}
			if len(e.svc.listPasskeys(u.ID)) != 1 {
				t.Fatal("passkey vanished")
			}
			if r := e.do("DELETE", path, map[string]any{"password": "right-password"}, e.token(u)); r.Code != 200 {
				t.Fatalf("delete = %+v", r)
			}
			if len(e.svc.listPasskeys(u.ID)) != 0 {
				t.Fatal("passkey not deleted")
			}
			// deleted credential can no longer sign in
			b := e.loginBegin("")
			if r := e.loginFinish(b.Data["sessionId"], a.assert(optsOf(b.Data), 1, true)); r.Code == 200 {
				t.Fatalf("deleted passkey still works: %+v", r)
			}
		})

		t.Run("passwordless_account_cannot_delete_its_only_method", func(t *testing.T) {
			u := e.mkUser("pk_jules", "") // OAuth-style account: unusable password
			a := newSoftAuth(t)
			id, _ := e.registerPasskey(u, a, "only")
			path := "/api/v1/users/me/passkeys/" + strconv.FormatInt(id, 10)
			if r := e.do("DELETE", path, map[string]any{}, e.token(u)); r.Code != 409 {
				t.Fatalf("deleting the only sign-in method = %+v", r)
			}
			// with a second method it is allowed (no TOTP => no code needed)
			a2 := newSoftAuth(t)
			e.registerPasskey(u, a2, "second")
			if r := e.do("DELETE", path, map[string]any{}, e.token(u)); r.Code != 200 {
				t.Fatalf("delete with another method left = %+v", r)
			}
		})

		t.Run("disabled_account_cannot_login", func(t *testing.T) {
			u := e.mkUser("pk_kate", "pw-kate-123")
			a := newSoftAuth(t)
			e.registerPasskey(u, a, "k")
			db.Model(&data.User{}).Where("id = ?", u.ID).Update("status", 0)
			b := e.loginBegin("")
			r := e.loginFinish(b.Data["sessionId"], a.assert(optsOf(b.Data), 1, true))
			if r.Code != 403 || str(r.Data, "token") != "" {
				t.Fatalf("disabled account = %+v", r)
			}
		})

		t.Run("concurrent_finish_single_winner", func(t *testing.T) {
			u := e.mkUser("pk_leo", "pw-leo-1234")
			a := newSoftAuth(t)
			e.registerPasskey(u, a, "k")
			b := e.loginBegin("")
			cred := a.assert(optsOf(b.Data), 1, true)
			var wg sync.WaitGroup
			var mu sync.Mutex
			wins := 0
			for i := 0; i < 8; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if r := e.loginFinish(b.Data["sessionId"], cred); r.Code == 200 {
						mu.Lock()
						wins++
						mu.Unlock()
					}
				}()
			}
			wg.Wait()
			if wins != 1 {
				t.Fatalf("%d concurrent finishes succeeded, want exactly 1", wins)
			}
		})

		t.Run("begin_is_rate_limited", func(t *testing.T) {
			var last altResp
			for i := 0; i < 40; i++ {
				last = e.doFrom("POST", "/api/v1/auth/passkey/login/begin", map[string]any{}, "", "203.0.113.77")
				if last.Code == 429 {
					break
				}
			}
			if last.Code != 429 || last.Data["retryAfter"] == nil {
				t.Fatalf("no 429 with retryAfter: %+v", last)
			}
		})

		t.Run("demo_mode_blocks", func(t *testing.T) {
			t.Setenv("AI_PANEL_MODE", "demo")
			if pk, qr, oa := e.svc.altCapabilities(); pk || qr || len(oa) != 0 {
				t.Fatal("capabilities must be off in demo mode")
			}
			if r := e.loginBegin(""); r.Code != 403 {
				t.Fatalf("passkey begin in demo = %+v", r)
			}
		})
	})
}
