package oauthx

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestFromEnvRequiresIDAndSecret(t *testing.T) {
	env := map[string]string{
		"AI_PANEL_OAUTH_GITHUB_CLIENT_ID": "gid", "AI_PANEL_OAUTH_GITHUB_CLIENT_SECRET": "gs",
		"AI_PANEL_OAUTH_GOOGLE_CLIENT_ID":  "only-id",
		"AI_PANEL_OAUTH_DISCORD_CLIENT_ID": " did ", "AI_PANEL_OAUTH_DISCORD_CLIENT_SECRET": " ds ",
	}
	got := FromEnv(func(k string) string { return env[k] })
	if len(got) != 2 || got["github"] == nil || got["discord"] == nil || got["google"] != nil {
		t.Fatalf("providers: %v", SortedIDs(got))
	}
	if got["discord"].ClientID != "did" || got["discord"].ClientSecret != "ds" {
		t.Fatal("values must be trimmed")
	}
	if ids := SortedIDs(got); strings.Join(ids, ",") != "github,discord" {
		t.Fatalf("order: %v", ids)
	}
}

func TestAuthCodeURLPKCE(t *testing.T) {
	p, _ := Builtin("google")
	p.ClientID = "cid"
	v, err := NewVerifier()
	if err != nil || len(v) < 43 {
		t.Fatalf("verifier %q %v", v, err)
	}
	u, _ := url.Parse(p.AuthCodeURL("https://x/cb", "st", v))
	q := u.Query()
	sum := sha256.Sum256([]byte(v))
	if q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) || q.Get("code_challenge_method") != "S256" ||
		q.Get("state") != "st" || q.Get("redirect_uri") != "https://x/cb" || q.Get("scope") != "openid email profile" {
		t.Fatalf("url: %s", u)
	}
	if strings.Contains(u.String(), "secret") {
		t.Fatal("no secrets in the authorize URL")
	}
	// no verifier => no PKCE params
	u, _ = url.Parse(p.AuthCodeURL("https://x/cb", "st", ""))
	if u.Query().Get("code_challenge") != "" {
		t.Fatal("unexpected challenge")
	}
	a, _ := NewVerifier()
	b, _ := NewVerifier()
	if a == b {
		t.Fatal("verifiers must be random")
	}
}

func TestExchangeAndIdentityErrorsNeverLeakSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token-err":
			_, _ = w.Write([]byte(`{"error":"bad_verification_code","error_description":"client_secret=TOPSECRET"}`))
		case "/token-html":
			w.WriteHeader(502)
			_, _ = w.Write([]byte("<html>TOPSECRET</html>"))
		case "/me":
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"message":"TOPSECRET"}`))
		}
	}))
	defer srv.Close()
	p := &Provider{ID: "github", TokenURL: srv.URL + "/token-err", UserInfoURL: srv.URL + "/me", ClientID: "id", ClientSecret: "TOPSECRET"}
	c := &Client{}
	_, err := c.Exchange(context.Background(), p, "code", "https://x/cb", "v")
	if err == nil || strings.Contains(err.Error(), "TOPSECRET") || !strings.Contains(err.Error(), "bad_verification_code") {
		t.Fatalf("error: %v", err)
	}
	p.TokenURL = srv.URL + "/token-html"
	if _, err = c.Exchange(context.Background(), p, "code", "https://x/cb", "v"); err == nil || strings.Contains(err.Error(), "TOPSECRET") {
		t.Fatalf("error: %v", err)
	}
	if _, err = c.FetchIdentity(context.Background(), p, "tok"); err == nil || strings.Contains(err.Error(), "TOPSECRET") {
		t.Fatalf("identity error: %v", err)
	}
	// unreachable host: generic error without URL/body
	p.TokenURL = "http://127.0.0.1:1/token"
	if _, err = c.Exchange(context.Background(), p, "code", "u", "v"); err == nil || strings.Contains(err.Error(), "TOPSECRET") {
		t.Fatalf("unreachable error: %v", err)
	}
}

func TestIdentityNormalisation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gh/user":
			_, _ = w.Write([]byte(`{"id":42,"login":"octo","name":"Octo","email":"public-unverified@x.io"}`))
		case "/gh/emails":
			_, _ = w.Write([]byte(`[{"email":"a@x.io","primary":false,"verified":true},{"email":"Primary@X.io","primary":true,"verified":true}]`))
		case "/gh2/emails":
			_, _ = w.Write([]byte(`[{"email":"p@x.io","primary":true,"verified":false}]`))
		case "/g":
			_, _ = w.Write([]byte(`{"sub":"s1","email":"Me@Example.com","email_verified":true,"name":"Me"}`))
		case "/d":
			_, _ = w.Write([]byte(`{"id":"77","username":"disc","global_name":"","email":"d@x.io","verified":false}`))
		}
	}))
	defer srv.Close()
	c := &Client{}
	ctx := context.Background()

	id, err := c.FetchIdentity(ctx, &Provider{ID: "github", UserInfoURL: srv.URL + "/gh/user", EmailsURL: srv.URL + "/gh/emails"}, "t")
	if err != nil || id.Subject != "42" || id.Email != "primary@x.io" || !id.EmailVerified {
		t.Fatalf("github: %+v %v", id, err)
	}
	// the public profile e-mail is never trusted; unverified primary => no e-mail
	id, err = c.FetchIdentity(ctx, &Provider{ID: "github", UserInfoURL: srv.URL + "/gh/user", EmailsURL: srv.URL + "/gh2/emails"}, "t")
	if err != nil || id.EmailVerified || id.Email != "" {
		t.Fatalf("github unverified: %+v %v", id, err)
	}
	id, err = c.FetchIdentity(ctx, &Provider{ID: "google", UserInfoURL: srv.URL + "/g"}, "t")
	if err != nil || id.Subject != "s1" || id.Email != "me@example.com" || !id.EmailVerified || id.Login != "Me" {
		t.Fatalf("google: %+v %v", id, err)
	}
	id, err = c.FetchIdentity(ctx, &Provider{ID: "discord", UserInfoURL: srv.URL + "/d"}, "t")
	if err != nil || id.Subject != "77" || id.EmailVerified || id.Name != "disc" {
		t.Fatalf("discord: %+v %v", id, err)
	}
	if _, err = c.FetchIdentity(ctx, &Provider{ID: "other"}, "t"); err == nil {
		t.Fatal("unknown provider must fail")
	}
}
