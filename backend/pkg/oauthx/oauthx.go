// Package oauthx is a small OAuth2 authorization-code client (PKCE S256) for the "sign in with"
// providers AI Panel supports: GitHub, Google and Discord.
//
// It only knows how to build the authorization URL, exchange a code for an access token and read a
// normalised identity (stable subject, login, email + whether the provider verified it). The HTTP
// client is injectable so tests can run against an httptest fake provider.
//
// Secrets: client secrets and tokens are never included in returned errors or logs.
package oauthx

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Provider describes one OAuth2 provider and the application credentials for it.
type Provider struct {
	ID   string // github | google | discord
	Name string // display name

	AuthURL     string
	TokenURL    string
	UserInfoURL string
	// EmailsURL is only used by GitHub (/user/emails) to find the primary verified address.
	EmailsURL string
	Scopes    []string
	// PKCE adds code_challenge (S256) / code_verifier. Providers that ignore it are unaffected.
	PKCE bool

	ClientID     string
	ClientSecret string
}

// Configured reports whether the application credentials are present.
func (p *Provider) Configured() bool {
	return p != nil && strings.TrimSpace(p.ClientID) != "" && strings.TrimSpace(p.ClientSecret) != ""
}

// Identity is the normalised provider account.
type Identity struct {
	Provider      string
	Subject       string // stable provider user id
	Login         string // username / handle
	Name          string
	Email         string // lower-cased; only meaningful with EmailVerified
	EmailVerified bool
}

// Order is the stable display order of the built-in providers.
var Order = []string{"github", "google", "discord"}

// Builtin returns the endpoint configuration for a provider id (without credentials).
func Builtin(id string) (*Provider, bool) {
	switch id {
	case "github":
		return &Provider{
			ID: "github", Name: "GitHub",
			AuthURL:     "https://github.com/login/oauth/authorize",
			TokenURL:    "https://github.com/login/oauth/access_token",
			UserInfoURL: "https://api.github.com/user",
			EmailsURL:   "https://api.github.com/user/emails",
			Scopes:      []string{"read:user", "user:email"},
			PKCE:        true,
		}, true
	case "google":
		return &Provider{
			ID: "google", Name: "Google",
			AuthURL:     "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL:    "https://oauth2.googleapis.com/token",
			UserInfoURL: "https://openidconnect.googleapis.com/v1/userinfo",
			Scopes:      []string{"openid", "email", "profile"},
			PKCE:        true,
		}, true
	case "discord":
		return &Provider{
			ID: "discord", Name: "Discord",
			AuthURL:     "https://discord.com/oauth2/authorize",
			TokenURL:    "https://discord.com/api/oauth2/token",
			UserInfoURL: "https://discord.com/api/users/@me",
			Scopes:      []string{"identify", "email"},
			PKCE:        true,
		}, true
	}
	return nil, false
}

// EnvName returns AI_PANEL_OAUTH_<ID>_<suffix>.
func EnvName(id, suffix string) string {
	return "AI_PANEL_OAUTH_" + strings.ToUpper(id) + "_" + suffix
}

// FromEnv returns the providers whose client id and secret are both set, keyed by id.
func FromEnv(getenv func(string) string) map[string]*Provider {
	if getenv == nil {
		getenv = os.Getenv
	}
	out := map[string]*Provider{}
	for _, id := range Order {
		p, _ := Builtin(id)
		p.ClientID = strings.TrimSpace(getenv(EnvName(id, "CLIENT_ID")))
		p.ClientSecret = strings.TrimSpace(getenv(EnvName(id, "CLIENT_SECRET")))
		if p.Configured() {
			out[id] = p
		}
	}
	return out
}

// SortedIDs returns provider ids in the stable display order.
func SortedIDs(m map[string]*Provider) []string {
	var ids []string
	for _, id := range Order {
		if _, ok := m[id]; ok {
			ids = append(ids, id)
		}
	}
	var extra []string
	for id := range m {
		known := false
		for _, o := range Order {
			if o == id {
				known = true
			}
		}
		if !known {
			extra = append(extra, id)
		}
	}
	sort.Strings(extra)
	return append(ids, extra...)
}

// Client performs the HTTP side of the flow.
type Client struct {
	// HTTP is the transport; nil = a client with a 10 s timeout.
	HTTP *http.Client
}

func (c *Client) http() *http.Client {
	if c != nil && c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// NewVerifier returns a random PKCE code_verifier (43 chars, 256 bits).
func NewVerifier() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Challenge is the S256 code_challenge for a verifier.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// AuthCodeURL builds the provider authorization URL. verifier may be empty (no PKCE).
func (p *Provider) AuthCodeURL(redirectURI, state, verifier string) string {
	q := url.Values{}
	q.Set("client_id", p.ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("scope", strings.Join(p.Scopes, " "))
	q.Set("state", state)
	if p.PKCE && verifier != "" {
		q.Set("code_challenge", Challenge(verifier))
		q.Set("code_challenge_method", "S256")
	}
	if p.ID == "google" {
		q.Set("prompt", "select_account")
	}
	sep := "?"
	if strings.Contains(p.AuthURL, "?") {
		sep = "&"
	}
	return p.AuthURL + sep + q.Encode()
}

// Exchange trades an authorization code for an access token.
func (c *Client) Exchange(ctx context.Context, p *Provider, code, redirectURI, verifier string) (string, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", p.ClientID)
	form.Set("client_secret", p.ClientSecret)
	if p.PKCE && verifier != "" {
		form.Set("code_verifier", verifier)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", errors.New("oauthx: bad token url")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	body, status, err := c.do(req)
	if err != nil {
		return "", err
	}
	var tr struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if jerr := json.Unmarshal(body, &tr); jerr != nil {
		return "", fmt.Errorf("oauthx: token response not json (status %d)", status)
	}
	if tr.Error != "" {
		return "", fmt.Errorf("oauthx: token error %q", sanitizeCode(tr.Error))
	}
	if status/100 != 2 || tr.AccessToken == "" {
		return "", fmt.Errorf("oauthx: token exchange failed (status %d)", status)
	}
	return tr.AccessToken, nil
}

// FetchIdentity reads the signed-in account with an access token.
func (c *Client) FetchIdentity(ctx context.Context, p *Provider, accessToken string) (*Identity, error) {
	switch p.ID {
	case "github":
		return c.githubIdentity(ctx, p, accessToken)
	case "google":
		return c.googleIdentity(ctx, p, accessToken)
	case "discord":
		return c.discordIdentity(ctx, p, accessToken)
	}
	return nil, errors.New("oauthx: unknown provider")
}

func (c *Client) getJSON(ctx context.Context, rawURL, token string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return errors.New("oauthx: bad url")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "ai-panel")
	body, status, err := c.do(req)
	if err != nil {
		return err
	}
	if status/100 != 2 {
		return fmt.Errorf("oauthx: userinfo status %d", status)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return errors.New("oauthx: userinfo not json")
	}
	return nil
}

// do runs the request and returns the (size-limited) body. Transport errors are reduced to a
// generic message: net/http errors embed the URL which is fine, but never the headers/body.
func (c *Client) do(req *http.Request) ([]byte, int, error) {
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, 0, errors.New("oauthx: request failed")
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, 0, errors.New("oauthx: read failed")
	}
	return b, resp.StatusCode, nil
}

func sanitizeCode(s string) string {
	if len(s) > 64 {
		s = s[:64]
	}
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func (c *Client) githubIdentity(ctx context.Context, p *Provider, tok string) (*Identity, error) {
	var u struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
		Name  string `json:"name"`
	}
	if err := c.getJSON(ctx, p.UserInfoURL, tok, &u); err != nil {
		return nil, err
	}
	if u.ID == 0 {
		return nil, errors.New("oauthx: github user has no id")
	}
	id := &Identity{Provider: "github", Subject: strconv.FormatInt(u.ID, 10), Login: u.Login, Name: u.Name}
	// The public profile email is unverified/optional; only a primary AND verified address from
	// /user/emails is trusted.
	if p.EmailsURL != "" {
		var emails []struct {
			Email    string `json:"email"`
			Primary  bool   `json:"primary"`
			Verified bool   `json:"verified"`
		}
		if err := c.getJSON(ctx, p.EmailsURL, tok, &emails); err != nil {
			return nil, err
		}
		for _, e := range emails {
			if e.Primary && e.Verified && strings.TrimSpace(e.Email) != "" {
				id.Email = normEmail(e.Email)
				id.EmailVerified = true
				break
			}
		}
	}
	return id, nil
}

func (c *Client) googleIdentity(ctx context.Context, p *Provider, tok string) (*Identity, error) {
	var u struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := c.getJSON(ctx, p.UserInfoURL, tok, &u); err != nil {
		return nil, err
	}
	if u.Sub == "" {
		return nil, errors.New("oauthx: google user has no sub")
	}
	login := u.Email
	if i := strings.IndexByte(login, '@'); i > 0 {
		login = login[:i]
	}
	return &Identity{
		Provider: "google", Subject: u.Sub, Login: login, Name: u.Name,
		Email: normEmail(u.Email), EmailVerified: u.EmailVerified && strings.TrimSpace(u.Email) != "",
	}, nil
}

func (c *Client) discordIdentity(ctx context.Context, p *Provider, tok string) (*Identity, error) {
	var u struct {
		ID         string `json:"id"`
		Username   string `json:"username"`
		GlobalName string `json:"global_name"`
		Email      string `json:"email"`
		Verified   bool   `json:"verified"`
	}
	if err := c.getJSON(ctx, p.UserInfoURL, tok, &u); err != nil {
		return nil, err
	}
	if u.ID == "" {
		return nil, errors.New("oauthx: discord user has no id")
	}
	name := u.GlobalName
	if name == "" {
		name = u.Username
	}
	return &Identity{
		Provider: "discord", Subject: u.ID, Login: u.Username, Name: name,
		Email: normEmail(u.Email), EmailVerified: u.Verified && strings.TrimSpace(u.Email) != "",
	}, nil
}
