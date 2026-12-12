package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	"github.com/ai-dashboad/ai-panel/backend/pkg/oauthx"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const (
	fakeClientSecret = "fake-client-secret-VALUE"
	fakeAccessToken  = "fake-access-token-VALUE"
	fakeAuthCode     = "fake-auth-code"
)

// fakeProvider is a local OAuth provider (token + userinfo endpoints) for github/google/discord.
type fakeProvider struct {
	srv *httptest.Server

	mu        sync.Mutex
	challenge string // PKCE challenge captured from the /start redirect
	tokenErr  bool
	// identity served by the userinfo endpoints
	subject, login, name, email string
	verified                    bool
	exchanges                   int
	pkceOK                      bool
	badRequests                 []string
}

func newFakeProvider(t *testing.T) *fakeProvider {
	f := &fakeProvider{subject: "1001", login: "octocat", name: "The Octocat", email: "octo@example.org", verified: true}
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = r.ParseForm()
		f.exchanges++
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		f.pkceOK = base64.RawURLEncoding.EncodeToString(sum[:]) == f.challenge && f.challenge != ""
		if f.tokenErr || r.PostForm.Get("client_secret") != fakeClientSecret || r.PostForm.Get("code") != fakeAuthCode ||
			r.PostForm.Get("grant_type") != "authorization_code" || !f.pkceOK ||
			!strings.HasSuffix(r.PostForm.Get("redirect_uri"), "/api/v1/auth/oauth/"+r.URL.Query().Get("p")+"/callback") && r.URL.Query().Get("p") != "" {
			f.badRequests = append(f.badRequests, "token")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"error":"bad_verification_code","error_description":"secret detail"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"` + fakeAccessToken + `","token_type":"bearer"}`))
	})
	authed := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer "+fakeAccessToken {
			http.Error(w, `{"message":"bad credentials"}`, http.StatusUnauthorized)
			return false
		}
		return true
	}
	mux.HandleFunc("/github/user", func(w http.ResponseWriter, r *http.Request) {
		if authed(w, r) {
			f.mu.Lock()
			defer f.mu.Unlock()
			id, _ := strconv.Atoi(f.subject)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "login": f.login, "name": f.name, "email": f.email})
		}
	})
	mux.HandleFunc("/github/emails", func(w http.ResponseWriter, r *http.Request) {
		if authed(w, r) {
			f.mu.Lock()
			defer f.mu.Unlock()
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"email": "noreply@users.example", "primary": false, "verified": true},
				{"email": f.email, "primary": true, "verified": f.verified},
			})
		}
	})
	mux.HandleFunc("/google/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if authed(w, r) {
			f.mu.Lock()
			defer f.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"sub": "g-" + f.subject, "email": f.email, "email_verified": f.verified, "name": f.name})
		}
	})
	mux.HandleFunc("/discord/me", func(w http.ResponseWriter, r *http.Request) {
		if authed(w, r) {
			f.mu.Lock()
			defer f.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "d-" + f.subject, "username": f.login, "global_name": f.name, "email": f.email, "verified": f.verified})
		}
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeProvider) providers() map[string]*oauthx.Provider {
	mk := func(id, name, user, emails string) *oauthx.Provider {
		return &oauthx.Provider{
			ID: id, Name: name, AuthURL: f.srv.URL + "/authorize", TokenURL: f.srv.URL + "/token?p=" + id,
			UserInfoURL: f.srv.URL + user, EmailsURL: emails, Scopes: []string{"s"}, PKCE: true,
			ClientID: "fake-client-id", ClientSecret: fakeClientSecret,
		}
	}
	return map[string]*oauthx.Provider{
		"github":  mk("github", "GitHub", "/github/user", f.srv.URL+"/github/emails"),
		"google":  mk("google", "Google", "/google/userinfo", ""),
		"discord": mk("discord", "Discord", "/discord/me", ""),
	}
}

// start performs GET /start and returns the parsed provider URL and the state cookie.
func (e *altEnv) oauthStart(f *fakeProvider, provider, redirect string) (loc *url.URL, cookie *http.Cookie, rec *httptest.ResponseRecorder) {
	e.t.Helper()
	path := "/api/v1/auth/oauth/" + provider + "/start"
	if redirect != "" {
		path += "?redirect=" + url.QueryEscape(redirect)
	}
	rec = e.raw("GET", path)
	if rec.Code != http.StatusFound {
		e.t.Fatalf("start status %d", rec.Code)
	}
	loc, _ = url.Parse(rec.Header().Get("Location"))
	for _, c := range rec.Result().Cookies() {
		if c.Name == oauthCookieName {
			cookie = c
		}
	}
	if loc != nil && f != nil {
		f.mu.Lock()
		f.challenge = loc.Query().Get("code_challenge")
		f.mu.Unlock()
	}
	return loc, cookie, rec
}

// fragment parses "/login/callback#a=b&c=d".
func fragmentOf(t *testing.T, location string) (path string, frag url.Values) {
	t.Helper()
	i := strings.IndexByte(location, '#')
	if i < 0 {
		return location, nil
	}
	v, err := url.ParseQuery(location[i+1:])
	if err != nil {
		t.Fatal(err)
	}
	return location[:i], v
}

// signIn runs start+callback for a provider and returns the callback's Location.
func (e *altEnv) signIn(f *fakeProvider, provider, redirect string) string {
	e.t.Helper()
	loc, cookie, _ := e.oauthStart(f, provider, redirect)
	cb := e.raw("GET", "/api/v1/auth/oauth/"+provider+"/callback?code="+fakeAuthCode+"&state="+url.QueryEscape(loc.Query().Get("state")), cookie)
	if cb.Code != http.StatusFound {
		e.t.Fatalf("callback status %d", cb.Code)
	}
	cleared := false
	for _, c := range cb.Result().Cookies() {
		if c.Name == oauthCookieName && c.MaxAge < 0 && c.Value == "" {
			cleared = true
		}
	}
	if !cleared {
		e.t.Fatal("callback must clear the state cookie")
	}
	if cb.Header().Get("Cache-Control") != "no-store" && !strings.Contains(cb.Header().Get("Location"), "error=") {
		e.t.Fatal("token redirect must not be cached")
	}
	return cb.Header().Get("Location")
}

func TestAltOAuth(t *testing.T) {
	// nothing may ever write the client secret or tokens to the log
	var logBuf bytes.Buffer
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		e := altNewEnv(t, db)
		f := newFakeProvider(t)
		oauthProvidersOverride = f.providers

		t.Run("capabilities", func(t *testing.T) {
			_, qr, oa := e.svc.altCapabilities()
			if !qr || len(oa) != 3 || oa[0]["id"] != "github" || oa[0]["name"] != "GitHub" || oa[1]["id"] != "google" || oa[2]["id"] != "discord" {
				t.Fatalf("oauth capabilities: %+v", oa)
			}
			oauthProvidersOverride = func() map[string]*oauthx.Provider {
				m := f.providers()
				delete(m, "google")
				m["discord"].ClientSecret = "" // half configured => hidden
				return m
			}
			defer func() { oauthProvidersOverride = f.providers }()
			_, _, oa = e.svc.altCapabilities()
			if len(oa) != 1 || oa[0]["id"] != "github" {
				t.Fatalf("only fully configured providers are listed: %+v", oa)
			}
			oauthProvidersOverride = f.providers
		})

		t.Run("start_redirect_and_cookie", func(t *testing.T) {
			loc, cookie, rec := e.oauthStart(f, "github", "/dashboard")
			q := loc.Query()
			if loc.Path != "/authorize" || q.Get("client_id") != "fake-client-id" || q.Get("response_type") != "code" ||
				q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") == "" ||
				q.Get("redirect_uri") != altTestOrigin+"/api/v1/auth/oauth/github/callback" {
				t.Fatalf("authorize url: %s", loc)
			}
			if strings.Contains(loc.String(), fakeClientSecret) {
				t.Fatal("client secret in authorize URL")
			}
			if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || !cookie.Secure ||
				cookie.MaxAge != 600 || cookie.Path != "/api/v1/auth/oauth" {
				t.Fatalf("state cookie attributes: %+v", cookie)
			}
			if !strings.HasPrefix(cookie.Value, q.Get("state")+".") {
				t.Fatal("cookie must carry the nonce + MAC")
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("start must not be cached")
			}
			// the verifier never leaves the server
			var st data.OAuthState
			db.Where("nonce = ?", q.Get("state")).First(&st)
			if st.Verifier == "" || strings.Contains(cookie.Value+loc.String(), st.Verifier) {
				t.Fatal("PKCE verifier leaked to the browser")
			}
			// unknown / unconfigured provider
			for _, p := range []string{"facebook", "x"} {
				rec := e.raw("GET", "/api/v1/auth/oauth/"+p+"/start")
				if rec.Header().Get("Location") != "/login?error=oauth_disabled" {
					t.Fatalf("%s: %s", p, rec.Header().Get("Location"))
				}
			}
		})

		t.Run("first_login_creates_user_and_billing", func(t *testing.T) {
			for _, prov := range []string{"github", "google", "discord"} {
				f.mu.Lock()
				f.subject, f.login, f.name, f.email, f.verified = "1001", "octo-"+prov, "Octo "+prov, prov+"-new@example.org", true
				f.mu.Unlock()
				loc := e.signIn(f, prov, "/dashboard")
				path, fr := fragmentOf(t, loc)
				if path != "/login/callback" || fr.Get("token") == "" || fr.Get("redirect") != "/dashboard" || fr.Get("expiresAt") == "" {
					t.Fatalf("%s callback location: %s", prov, loc)
				}
				claims, err := e.jwt.Parse(fr.Get("token"))
				if err != nil {
					t.Fatalf("%s token: %v", prov, err)
				}
				var u data.User
				if err := db.First(&u, claims.UserID).Error; err != nil {
					t.Fatal(err)
				}
				wantName := "octo-" + prov
				if prov == "google" {
					wantName = "google-new" // google has no handle: the e-mail local part is used
				}
				if u.Email != prov+"-new@example.org" || u.Role != "employee" || u.Status != 1 || u.Username != wantName {
					t.Fatalf("%s user: %+v", prov, u)
				}
				if hasUsablePassword(u.PasswordHash) || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte("")) == nil {
					t.Fatal("OAuth account must have an unusable password")
				}
				var acc data.BillingAccount
				if err := db.Where("user_id = ?", u.ID).First(&acc).Error; err != nil || acc.Currency != "USD" {
					t.Fatalf("billing account: %+v %v", acc, err)
				}
				links := e.svc.listOAuthLinks(u.ID)
				if len(links) != 1 || links[0]["provider"] != prov || links[0]["displayName"] != wantName {
					t.Fatalf("links: %+v", links)
				}
				// no password login with the placeholder hash
				r := e.do("POST", "/api/v1/auth/login", map[string]any{"usernameOrEmail": u.Username, "password": u.PasswordHash}, "")
				if r.Code == 200 {
					t.Fatal("logged in with the unusable hash")
				}
			}
			if !f.pkceOK {
				t.Fatal("token endpoint did not see a valid PKCE verifier")
			}
		})

		t.Run("returning_identity_logs_into_same_user", func(t *testing.T) {
			f.mu.Lock()
			f.subject, f.login, f.name, f.email, f.verified = "2002", "returner", "R", "returner@example.org", true
			f.mu.Unlock()
			l1 := e.signIn(f, "github", "")
			_, f1 := fragmentOf(t, l1)
			if f1.Get("redirect") != "/" {
				t.Fatalf("default redirect: %s", l1)
			}
			var users, idents int64
			db.Model(&data.User{}).Count(&users)
			db.Model(&data.OAuthIdentity{}).Count(&idents)
			// the provider-side email changes: still the same account (subject is the key)
			f.mu.Lock()
			f.email = "returner-new@example.org"
			f.mu.Unlock()
			l2 := e.signIn(f, "github", "")
			_, f2 := fragmentOf(t, l2)
			c1, _ := e.jwt.Parse(f1.Get("token"))
			c2, _ := e.jwt.Parse(f2.Get("token"))
			if c1 == nil || c2 == nil || c1.UserID != c2.UserID {
				t.Fatalf("different users: %v %v", c1, c2)
			}
			var users2, idents2 int64
			db.Model(&data.User{}).Count(&users2)
			db.Model(&data.OAuthIdentity{}).Count(&idents2)
			if users2 != users || idents2 != idents {
				t.Fatal("returning login created rows")
			}
		})

		t.Run("username_conflicts_are_deduplicated", func(t *testing.T) {
			e.mkUser("dupname", "pw-dup-12345")
			e.mkUser("dupname-2", "pw-dup-12345")
			e.mkUser("Dupname-3", "pw-dup-12345") // case-insensitive clash
			f.mu.Lock()
			f.subject, f.login, f.name, f.email, f.verified = "3003", "dupname", "D", "dup-oauth@example.org", true
			f.mu.Unlock()
			_, fr := fragmentOf(t, e.signIn(f, "github", ""))
			claims, _ := e.jwt.Parse(fr.Get("token"))
			var u data.User
			db.First(&u, claims.UserID)
			if u.Username != "dupname-4" {
				t.Fatalf("username = %q, want dupname-4", u.Username)
			}
			// weird provider logins are sanitised and reserved names avoided
			f.mu.Lock()
			f.subject, f.login, f.email = "3004", "admin", "adm@example.org"
			f.mu.Unlock()
			_, fr = fragmentOf(t, e.signIn(f, "github", ""))
			claims, _ = e.jwt.Parse(fr.Get("token"))
			db.First(&u, claims.UserID)
			if strings.EqualFold(u.Username, "admin") {
				t.Fatalf("OAuth user took a reserved username: %q", u.Username)
			}
		})

		t.Run("existing_email_is_not_auto_linked", func(t *testing.T) {
			local := e.mkUser("localonly", "pw-local-123")
			f.mu.Lock()
			f.subject, f.login, f.email, f.verified = "4004", "attacker", strings.ToUpper(local.Email), true
			f.mu.Unlock()
			var users, idents int64
			db.Model(&data.User{}).Count(&users)
			db.Model(&data.OAuthIdentity{}).Count(&idents)
			loc := e.signIn(f, "github", "")
			if loc != "/login?error=oauth_email_exists" {
				t.Fatalf("location = %s", loc)
			}
			var users2, idents2 int64
			db.Model(&data.User{}).Count(&users2)
			db.Model(&data.OAuthIdentity{}).Count(&idents2)
			if users2 != users || idents2 != idents {
				t.Fatal("rows created despite the conflict")
			}
			if e.svc.listOAuthLinks(local.ID) == nil || len(e.svc.listOAuthLinks(local.ID)) != 0 {
				t.Fatal("identity was linked to the existing account")
			}
		})

		t.Run("unverified_email_rejected", func(t *testing.T) {
			for _, prov := range []string{"github", "google", "discord"} {
				f.mu.Lock()
				f.subject, f.login, f.email, f.verified = "5005", "unverified-"+prov, prov+"-unv@example.org", false
				f.mu.Unlock()
				if loc := e.signIn(f, prov, ""); loc != "/login?error=oauth_email_unverified" {
					t.Fatalf("%s: %s", prov, loc)
				}
			}
			var n int64
			db.Model(&data.User{}).Where("email LIKE ?", "%-unv@example.org").Count(&n)
			if n != 0 {
				t.Fatal("user created for an unverified e-mail")
			}
			// no e-mail at all
			f.mu.Lock()
			f.email, f.verified = "", true
			f.mu.Unlock()
			if loc := e.signIn(f, "google", ""); loc != "/login?error=oauth_email_unverified" {
				t.Fatalf("missing email: %s", loc)
			}
			f.mu.Lock()
			f.verified = true
			f.mu.Unlock()
		})

		t.Run("state_tampering_and_csrf", func(t *testing.T) {
			f.mu.Lock()
			f.subject, f.login, f.email, f.verified = "6006", "csrf-victim", "csrf@example.org", true
			f.mu.Unlock()
			cb := func(code, state string, cookies ...*http.Cookie) string {
				return e.raw("GET", "/api/v1/auth/oauth/github/callback?code="+code+"&state="+url.QueryEscape(state), cookies...).Header().Get("Location")
			}
			const failed = "/login?error=oauth_failed"

			loc, cookie, _ := e.oauthStart(f, "github", "")
			state := loc.Query().Get("state")
			if got := cb(fakeAuthCode, state+"x", cookie); got != failed {
				t.Fatalf("modified state param: %s", got)
			}
			// that failed attempt did not burn the legit flow, but a missing cookie fails
			if got := cb(fakeAuthCode, state); got != failed {
				t.Fatalf("no cookie (login CSRF): %s", got)
			}
			forged := *cookie
			forged.Value = state + ".AAAA" + cookie.Value[len(state)+5:]
			if got := cb(fakeAuthCode, state, &forged); got != failed {
				t.Fatalf("forged MAC: %s", got)
			}
			// attacker's own flow: valid state+cookie pair from another browser must not match this state
			loc2, cookie2, _ := e.oauthStart(f, "github", "")
			if got := cb(fakeAuthCode, loc2.Query().Get("state"), cookie); got != failed {
				t.Fatalf("state from flow B with cookie from flow A: %s", got)
			}
			_ = cookie2
			if got := cb(fakeAuthCode, "", cookie); got != failed {
				t.Fatalf("empty state: %s", got)
			}
			// cookie signed for a nonce that was never issued
			fake := &http.Cookie{Name: oauthCookieName, Value: oauthCookieValue("never-issued")}
			if got := cb(fakeAuthCode, "never-issued", fake); got != failed {
				t.Fatalf("unknown nonce: %s", got)
			}
			// the genuine flow still completes, exactly once (restore flow A's PKCE challenge)
			f.mu.Lock()
			f.challenge = loc.Query().Get("code_challenge")
			f.mu.Unlock()
			if got := cb(fakeAuthCode, state, cookie); !strings.HasPrefix(got, "/login/callback#") || !strings.Contains(got, "token=") {
				t.Fatalf("legit callback: %s", got)
			}
			if got := cb(fakeAuthCode, state, cookie); got != failed {
				t.Fatalf("replayed callback: %s", got)
			}
			// expired state
			loc3, cookie3, _ := e.oauthStart(f, "github", "")
			db.Model(&data.OAuthState{}).Where("nonce = ?", loc3.Query().Get("state")).Update("expires_at", timeAgo())
			if got := cb(fakeAuthCode, loc3.Query().Get("state"), cookie3); got != failed {
				t.Fatalf("expired state: %s", got)
			}
			// state issued for github replayed on the google callback
			loc4, cookie4, _ := e.oauthStart(f, "github", "")
			if got := e.raw("GET", "/api/v1/auth/oauth/google/callback?code="+fakeAuthCode+"&state="+url.QueryEscape(loc4.Query().Get("state")), cookie4).Header().Get("Location"); got != failed {
				t.Fatalf("cross-provider state: %s", got)
			}
		})

		t.Run("provider_denied_and_exchange_failure", func(t *testing.T) {
			loc, cookie, _ := e.oauthStart(f, "github", "")
			got := e.raw("GET", "/api/v1/auth/oauth/github/callback?error=access_denied&state="+url.QueryEscape(loc.Query().Get("state")), cookie).Header().Get("Location")
			if got != "/login?error=oauth_denied" {
				t.Fatalf("denied: %s", got)
			}
			// wrong code => provider refuses => oauth_failed
			loc, cookie, _ = e.oauthStart(f, "github", "")
			got = e.raw("GET", "/api/v1/auth/oauth/github/callback?code=bogus&state="+url.QueryEscape(loc.Query().Get("state")), cookie).Header().Get("Location")
			if got != "/login?error=oauth_failed" {
				t.Fatalf("bad code: %s", got)
			}
			// userinfo failure
			loc, cookie, _ = e.oauthStart(f, "github", "")
			f.mu.Lock()
			f.tokenErr = true
			f.mu.Unlock()
			got = e.raw("GET", "/api/v1/auth/oauth/github/callback?code="+fakeAuthCode+"&state="+url.QueryEscape(loc.Query().Get("state")), cookie).Header().Get("Location")
			f.mu.Lock()
			f.tokenErr = false
			f.mu.Unlock()
			if got != "/login?error=oauth_failed" {
				t.Fatalf("token failure: %s", got)
			}
			// provider unreachable
			loc, cookie, _ = e.oauthStart(f, "github", "")
			oauthHTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("boom fake-client-secret-VALUE") })}
			got = e.raw("GET", "/api/v1/auth/oauth/github/callback?code="+fakeAuthCode+"&state="+url.QueryEscape(loc.Query().Get("state")), cookie).Header().Get("Location")
			oauthHTTPClient = nil
			if got != "/login?error=oauth_failed" {
				t.Fatalf("unreachable provider: %s", got)
			}
		})

		t.Run("open_redirect_is_impossible", func(t *testing.T) {
			f.mu.Lock()
			f.subject, f.login, f.name, f.email, f.verified = "7007", "redirector", "R", "redirector@example.org", true
			f.mu.Unlock()
			for _, evil := range []string{
				"https://evil.example/phish", "//evil.example", "/\\evil.example", "\\\\evil.example", "http:evil.example",
				"javascript:alert(1)", "/\t/evil.example", "/ /evil.example", "///evil.example", "/%2f%2fevil.example",
				"/a\r\nSet-Cookie: x=y", "evil.example", "/" + strings.Repeat("a", 600),
			} {
				_, fr := fragmentOf(t, e.signIn(f, "github", evil))
				if fr.Get("redirect") != "/" {
					t.Errorf("redirect %q => %q, want /", evil, fr.Get("redirect"))
				}
			}
			// legit same-site paths survive (query included), and are safely encoded in the fragment
			for _, ok := range []string{"/dashboard", "/keys?tab=new", "/a/b/c#frag"} {
				loc := e.signIn(f, "github", ok)
				_, fr := fragmentOf(t, loc)
				if fr.Get("redirect") != ok {
					t.Errorf("redirect %q => %q", ok, fr.Get("redirect"))
				}
			}
		})

		t.Run("disabled_account", func(t *testing.T) {
			f.mu.Lock()
			f.subject, f.login, f.name, f.email, f.verified = "8008", "soon-disabled", "S", "disabled@example.org", true
			f.mu.Unlock()
			e.signIn(f, "github", "")
			db.Model(&data.User{}).Where("email = ?", "disabled@example.org").Update("status", 0)
			if loc := e.signIn(f, "github", ""); loc != "/login?error=oauth_disabled" {
				t.Fatalf("disabled account: %s", loc)
			}
		})

		t.Run("mfa_required_redirects_without_session", func(t *testing.T) {
			f.mu.Lock()
			f.subject, f.login, f.name, f.email, f.verified = "9009", "mfa-user", "M", "mfa@example.org", true
			f.mu.Unlock()
			e.signIn(f, "github", "") // create
			altMFAOverride = fakeMFA{}
			defer func() { altMFAOverride = nil }()
			loc := e.signIn(f, "github", "/x")
			path, fr := fragmentOf(t, loc)
			if path != "/login/callback" || fr.Get("mfaToken") != "mfa-token-for-test" || fr.Get("token") != "" || fr.Get("redirect") != "/x" {
				t.Fatalf("mfa redirect: %s", loc)
			}
		})

		t.Run("link_and_unlink", func(t *testing.T) {
			pw := e.mkUser("linker", "pw-linker-123")
			f.mu.Lock()
			f.subject, f.login, f.name, f.email, f.verified = "1111", "linker-gh", "L", "linker-gh@example.org", true
			f.mu.Unlock()
			if r := e.do("POST", "/api/v1/users/me/oauth/github/link/start", map[string]any{}, ""); r.HTTP != 401 {
				t.Fatalf("anonymous link/start = %d", r.HTTP)
			}
			if r := e.do("POST", "/api/v1/users/me/oauth/nope/link/start", map[string]any{}, e.token(pw)); r.Code != 404 {
				t.Fatalf("unknown provider = %+v", r)
			}
			start := e.do("POST", "/api/v1/users/me/oauth/github/link/start", map[string]any{"redirect": "/settings?tab=security"}, e.token(pw))
			if start.Code != 200 {
				t.Fatalf("link start: %+v", start)
			}
			loc, _ := url.Parse(str(start.Data, "url"))
			f.mu.Lock()
			f.challenge = loc.Query().Get("code_challenge")
			f.mu.Unlock()
			var cookie *http.Cookie
			for _, c := range (&http.Response{Header: start.Header}).Cookies() {
				if c.Name == oauthCookieName {
					cookie = c
				}
			}
			if cookie == nil {
				t.Fatal("link start must set the state cookie")
			}
			cb := e.raw("GET", "/api/v1/auth/oauth/github/callback?code="+fakeAuthCode+"&state="+url.QueryEscape(loc.Query().Get("state")), cookie)
			if got := cb.Header().Get("Location"); got != "/settings?oauth_linked=github&tab=security" {
				t.Fatalf("link callback: %s", got)
			}
			links := e.svc.listOAuthLinks(pw.ID)
			if len(links) != 1 || links[0]["provider"] != "github" {
				t.Fatalf("links: %+v", links)
			}
			// no session / token handed out in link mode, and the linked identity now logs in as pw
			_, fr := fragmentOf(t, e.signIn(f, "github", ""))
			if c, _ := e.jwt.Parse(fr.Get("token")); c == nil || c.UserID != pw.ID {
				t.Fatalf("login via linked identity: %v", fr)
			}

			// the same external account cannot be linked to a second local user
			other := e.mkUser("linker2", "pw-linker2-12")
			start = e.do("POST", "/api/v1/users/me/oauth/github/link/start", map[string]any{}, e.token(other))
			loc, _ = url.Parse(str(start.Data, "url"))
			f.mu.Lock()
			f.challenge = loc.Query().Get("code_challenge")
			f.mu.Unlock()
			cookie = nil
			for _, c := range (&http.Response{Header: start.Header}).Cookies() {
				cookie = c
			}
			cb = e.raw("GET", "/api/v1/auth/oauth/github/callback?code="+fakeAuthCode+"&state="+url.QueryEscape(loc.Query().Get("state")), cookie)
			if got := cb.Header().Get("Location"); got != "/settings?oauth_error=oauth_already_linked" {
				t.Fatalf("double link: %s", got)
			}
			if len(e.svc.listOAuthLinks(other.ID)) != 0 {
				t.Fatal("identity linked twice")
			}

			// unlink: the account has a password, so it is allowed
			if r := e.do("DELETE", "/api/v1/users/me/oauth/github", nil, e.token(pw)); r.Code != 200 {
				t.Fatalf("unlink: %+v", r)
			}
			if r := e.do("DELETE", "/api/v1/users/me/oauth/github", nil, e.token(pw)); r.Code != 404 {
				t.Fatalf("unlink twice: %+v", r)
			}
			if len(e.svc.listOAuthLinks(pw.ID)) != 0 {
				t.Fatal("link still present")
			}
		})

		t.Run("cannot_unlink_only_login_method", func(t *testing.T) {
			f.mu.Lock()
			f.subject, f.login, f.name, f.email, f.verified = "1212", "oauth-only", "O", "oauth-only@example.org", true
			f.mu.Unlock()
			_, fr := fragmentOf(t, e.signIn(f, "github", ""))
			c, _ := e.jwt.Parse(fr.Get("token"))
			tok := fr.Get("token")
			if r := e.do("DELETE", "/api/v1/users/me/oauth/github", nil, tok); r.Code != 409 {
				t.Fatalf("unlinking the only method = %+v", r)
			}
			if len(e.svc.listOAuthLinks(c.UserID)) != 1 {
				t.Fatal("link removed despite being the only method")
			}
		})

		t.Run("demo_mode_disables_oauth", func(t *testing.T) {
			t.Setenv("AI_PANEL_MODE", "demo")
			if loc := e.raw("GET", "/api/v1/auth/oauth/github/start").Header().Get("Location"); loc != "/login?error=oauth_disabled" {
				t.Fatalf("start in demo: %s", loc)
			}
			if loc := e.raw("GET", "/api/v1/auth/oauth/github/callback?code=x&state=y").Header().Get("Location"); loc != "/login?error=oauth_disabled" {
				t.Fatalf("callback in demo: %s", loc)
			}
		})
	})

	if out := logBuf.String(); strings.Contains(out, fakeClientSecret) || strings.Contains(out, fakeAccessToken) || strings.Contains(out, fakeAuthCode) {
		t.Fatalf("secret material in the log output:\n%s", out)
	}
}

type fakeMFA struct{}

func (fakeMFA) oauthMFAChallenge(uid int64) (string, bool, error) {
	return "mfa-token-for-test", true, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSafeRedirect(t *testing.T) {
	cases := map[string]string{
		"/":                       "/",
		"/dashboard":              "/dashboard",
		"/a/b?x=1&y=2":            "/a/b?x=1&y=2",
		"":                        "/def",
		"dashboard":               "/def",
		"//evil.com":              "/def",
		"///evil.com":             "/def",
		"/\\evil.com":             "/def",
		"https://evil.com":        "/def",
		"http://evil.com/":        "/def",
		"javascript:alert(1)":     "/def",
		"/%2f%2fevil.com":         "/def",
		"/path\nX: y":             "/def",
		"/path\x00":               "/def",
		"/ok%5Cdecoded-backslash": "/def",
		"/with space":             "/def",
		"  /trimmed ":             "/trimmed",
	}
	for in, want := range cases {
		if got := safeRedirect(in, "/def"); got != want {
			t.Errorf("safeRedirect(%q) = %q, want %q", in, got, want)
		}
	}
}

func timeAgo() time.Time { return time.Now().Add(-time.Minute) }
