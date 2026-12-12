// Package captcha verifies Cloudflare Turnstile responses on the server side.
//
// Configuration: AI_PANEL_TURNSTILE_SITE_KEY (public, sent to the browser) and
// AI_PANEL_TURNSTILE_SECRET (server only). Both must be set; otherwise captcha is disabled.
package captcha

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Environment variables.
const (
	EnvSiteKey = "AI_PANEL_TURNSTILE_SITE_KEY"
	EnvSecret  = "AI_PANEL_TURNSTILE_SECRET"
)

// VerifyURL is Cloudflare's siteverify endpoint.
const VerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// maxTokenLen bounds what we forward (Turnstile tokens are < 2048 chars).
const maxTokenLen = 4096

// Verifier checks a client-side captcha token.
type Verifier interface {
	// Verify reports whether token is valid for the client (remoteIP may be empty).
	// A transport/provider failure is returned as an error (callers fail closed).
	Verify(ctx context.Context, token, remoteIP string) (bool, error)
	// SiteKey is the public key the frontend renders.
	SiteKey() string
	// Provider is the identifier reported by /auth/config.
	Provider() string
}

// HTTPDoer lets tests inject a fake transport.
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

// Turnstile is the Cloudflare implementation.
type Turnstile struct {
	siteKey string
	secret  string
	url     string
	client  HTTPDoer
}

// NewTurnstile builds a verifier. client nil = http.Client with a 5 s timeout; endpoint "" = VerifyURL.
func NewTurnstile(siteKey, secret, endpoint string, client HTTPDoer) *Turnstile {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	if endpoint == "" {
		endpoint = VerifyURL
	}
	return &Turnstile{siteKey: siteKey, secret: secret, url: endpoint, client: client}
}

// FromEnv returns nil when Turnstile is not (fully) configured.
func FromEnv() Verifier {
	site, secret := strings.TrimSpace(os.Getenv(EnvSiteKey)), strings.TrimSpace(os.Getenv(EnvSecret))
	if site == "" || secret == "" {
		return nil
	}
	return NewTurnstile(site, secret, "", nil)
}

func (t *Turnstile) SiteKey() string  { return t.siteKey }
func (t *Turnstile) Provider() string { return "turnstile" }

// Verify posts the token to Cloudflare. Empty or oversized tokens are rejected without a request.
func (t *Turnstile) Verify(ctx context.Context, token, remoteIP string) (bool, error) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > maxTokenLen {
		return false, nil
	}
	form := url.Values{"secret": {t.secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.url, strings.NewReader(form.Encode()))
	if err != nil {
		return false, errors.New("captcha: build request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.client.Do(req)
	if err != nil {
		return false, errors.New("captcha: provider unreachable") // never include the URL/secret
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, errors.New("captcha: provider status " + http.StatusText(resp.StatusCode))
	}
	var out struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil {
		return false, errors.New("captcha: bad provider response")
	}
	return out.Success, nil
}
