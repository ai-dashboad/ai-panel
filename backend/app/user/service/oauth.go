package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/oauthx"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OAuth sign-in / linking (github, google, discord). Owner: auth-alt.
//
// Flow: GET start -> row in t_oauth_state (single use, 10 min) + signed cookie holding only the
// nonce -> provider -> GET callback: cookie MAC + state param + row must agree (CSRF), the code is
// exchanged with PKCE, the identity read, then login/create/link. Results are 302 redirects to the
// SPA; the JWT travels in the URL fragment only.

const (
	oauthStateTTL    = 10 * time.Minute
	oauthCookieName  = "ai_panel_oauth_state"
	oauthCookiePath  = "/api/v1/auth/oauth"
	oauthModeLogin   = "login"
	oauthModeLink    = "link"
	oauthDefaultLink = "/settings"
)

// Test seams (package-private, nil/zero in production).
var (
	oauthProvidersOverride func() map[string]*oauthx.Provider
	oauthHTTPClient        *http.Client
)

// oauthProviders returns the providers with BOTH client id and secret configured.
// Credentials prefer t_system_setting, then AI_PANEL_OAUTH_* env.
func oauthProviders() map[string]*oauthx.Provider {
	if oauthProvidersOverride == nil {
		return system.OAuthProviders(altSettingsDB)
	}
	out := map[string]*oauthx.Provider{}
	for id, p := range oauthProvidersOverride() {
		if p.Configured() {
			out[id] = p
		}
	}
	return out
}

func oauthProvider(id string) (*oauthx.Provider, bool) {
	p, ok := oauthProviders()[id]
	return p, ok && p.Configured()
}

// safeRedirect returns raw when it is a same-site absolute path, else def. It refuses
// scheme-relative ("//host"), backslash tricks, control characters, and anything with a scheme
// or host, so the post-login redirect can never leave the site.
func safeRedirect(raw, def string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 512 || raw[0] != '/' {
		return def
	}
	if strings.HasPrefix(raw, "//") || strings.Contains(raw, `\`) {
		return def
	}
	for _, r := range raw {
		if r <= 0x20 || r == 0x7f {
			return def
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" {
		return def
	}
	if strings.HasPrefix(u.Path, "//") || strings.Contains(u.Path, `\`) {
		return def
	}
	return raw
}

func oauthCookieValue(nonce string) string {
	m := hmac.New(sha256.New, altSecretKey("oauth-state"))
	m.Write([]byte(nonce))
	return nonce + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// oauthCookieNonce verifies the cookie signature and returns the nonce.
func oauthCookieNonce(r *http.Request) (string, bool) {
	c, err := r.Cookie(oauthCookieName)
	if err != nil || len(c.Value) > 256 {
		return "", false
	}
	i := strings.IndexByte(c.Value, '.')
	if i <= 0 {
		return "", false
	}
	nonce := c.Value[:i]
	if subtle.ConstantTimeCompare([]byte(c.Value), []byte(oauthCookieValue(nonce))) != 1 {
		return "", false
	}
	return nonce, true
}

func oauthSetCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: oauthCookieName, Value: value, Path: oauthCookiePath, MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(altBaseURL(r), "https://"),
	})
}

func oauthRedirectURI(r *http.Request, provider string) string {
	return altBaseURL(r) + "/api/v1/auth/oauth/" + provider + "/callback"
}

// beginOAuth stores the one-time state, sets the cookie and returns the provider URL.
func (s *UserService) beginOAuth(w http.ResponseWriter, r *http.Request, p *oauthx.Provider, mode string, uid int64, redirect string) (string, error) {
	nonce, err := randToken(32)
	if err != nil {
		return "", err
	}
	verifier, err := oauthx.NewVerifier()
	if err != nil {
		return "", err
	}
	now := time.Now()
	_ = s.DB.Where("expires_at < ?", now).Delete(&data.OAuthState{}).Error
	redirectURI := oauthRedirectURI(r, p.ID)
	if err := s.DB.Create(&data.OAuthState{
		Nonce: nonce, Provider: p.ID, Mode: mode, UserID: uid, Verifier: verifier,
		RedirectURI: redirectURI, Redirect: redirect, ExpiresAt: now.Add(oauthStateTTL), CreatedAt: now,
	}).Error; err != nil {
		return "", err
	}
	oauthSetCookie(w, r, oauthCookieValue(nonce), int(oauthStateTTL.Seconds()))
	return p.AuthCodeURL(redirectURI, nonce, verifier), nil
}

func oauthFailRedirect(w http.ResponseWriter, r *http.Request, code string) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/login?error="+url.QueryEscape(code), http.StatusFound)
}

func (s *UserService) oauthStart(w http.ResponseWriter, r *http.Request) {
	if demoOff(r) {
		oauthFailRedirect(w, r, "oauth_disabled")
		return
	}
	p, ok := oauthProvider(r.PathValue("provider"))
	if !ok {
		oauthFailRedirect(w, r, "oauth_disabled")
		return
	}
	redirectTo := safeRedirect(r.URL.Query().Get("redirect"), "/")
	if !altRateLimitQuiet(r, "oauth:start:"+altClientIP(r), 30) {
		oauthFailRedirect(w, r, "oauth_failed")
		return
	}
	authURL, err := s.beginOAuth(w, r, p, oauthModeLogin, 0, redirectTo)
	if err != nil {
		oauthFailRedirect(w, r, "oauth_failed")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s *UserService) oauthLinkStart(w http.ResponseWriter, r *http.Request) {
	if altBlockedInDemo(w) {
		return
	}
	uid, _ := mw.UserID(r.Context())
	p, ok := oauthProvider(r.PathValue("provider"))
	if !ok {
		altFail(w, bizerr.NotFound, "Provider not enabled")
		return
	}
	var req struct {
		Redirect string `json:"redirect"`
	}
	if !altDecode(w, r, &req, 0) {
		return
	}
	var cnt int64
	s.DB.Model(&data.User{}).Where("id = ? AND status = 1", uid).Count(&cnt)
	if cnt != 1 {
		altFail(w, bizerr.Forbidden, "Account is disabled")
		return
	}
	authURL, err := s.beginOAuth(w, r, p, oauthModeLink, uid, safeRedirect(req.Redirect, oauthDefaultLink))
	if err != nil {
		altFail(w, bizerr.InternalError, "Internal error")
		return
	}
	altOK(w, map[string]any{"url": authURL})
}

func (s *UserService) oauthUnlink(w http.ResponseWriter, r *http.Request) {
	if altBlockedInDemo(w) {
		return
	}
	uid, _ := mw.UserID(r.Context())
	provider := r.PathValue("provider")
	err := s.removeLoginMethod(uid, func(tx *gorm.DB) (bool, error) {
		res := tx.Where("user_id = ? AND provider = ?", uid, provider).Delete(&data.OAuthIdentity{})
		return res.RowsAffected > 0, res.Error
	})
	switch {
	case errors.Is(err, errNotFound):
		altFail(w, bizerr.NotFound, "Provider is not linked")
	case errors.Is(err, errLastMethod):
		altFail(w, bizerr.Conflict, "Cannot remove your only sign-in method")
	case err != nil:
		altFail(w, bizerr.InternalError, "Internal error")
	default:
		altOK(w, map[string]any{"ok": true})
	}
}

var (
	errLastMethod = errors.New("last sign-in method")
	errNotFound   = errors.New("not found")
)

// removeLoginMethod runs del in a transaction holding the user row lock and rolls it back when it
// would leave the account with no way to sign in (password, passkey or OAuth).
func (s *UserService) removeLoginMethod(uid int64, del func(tx *gorm.DB) (bool, error)) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var u data.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, uid).Error; err != nil {
			return errNotFound
		}
		removed, err := del(tx)
		if err != nil {
			return err
		}
		if !removed {
			return errNotFound
		}
		n := 0
		if hasUsablePassword(u.PasswordHash) {
			n++
		}
		var c int64
		tx.Model(&data.PasskeyCredential{}).Where("user_id = ?", uid).Count(&c)
		n += int(c)
		tx.Model(&data.OAuthIdentity{}).Where("user_id = ?", uid).Count(&c)
		n += int(c)
		if n < 1 {
			return errLastMethod
		}
		return nil
	})
}

// ---- callback ----

func (s *UserService) oauthCallback(w http.ResponseWriter, r *http.Request) {
	if demoOff(r) {
		oauthFailRedirect(w, r, "oauth_disabled")
		return
	}
	providerID := r.PathValue("provider")
	q := r.URL.Query()
	// The cookie is consumed on every outcome (headers must be set before any redirect is written);
	// the state row is single use as well.
	oauthSetCookie(w, r, "", -1)

	nonce, ok := oauthCookieNonce(r)
	state := q.Get("state")
	if !ok || state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(nonce)) != 1 {
		oauthFailRedirect(w, r, "oauth_failed")
		return
	}
	var st data.OAuthState
	if s.DB.Where("nonce = ?", nonce).First(&st).Error != nil {
		oauthFailRedirect(w, r, "oauth_failed")
		return
	}
	if res := s.DB.Where("id = ?", st.ID).Delete(&data.OAuthState{}); res.Error != nil || res.RowsAffected != 1 {
		oauthFailRedirect(w, r, "oauth_failed") // replayed callback
		return
	}
	if time.Now().After(st.ExpiresAt) || st.Provider != providerID {
		oauthFailRedirect(w, r, "oauth_failed")
		return
	}
	p, ok := oauthProvider(providerID)
	if !ok {
		s.oauthDone(w, r, st, "oauth_disabled")
		return
	}
	if q.Get("error") != "" {
		s.oauthDone(w, r, st, "oauth_denied")
		return
	}
	code := q.Get("code")
	if code == "" || len(code) > 2048 {
		s.oauthDone(w, r, st, "oauth_failed")
		return
	}
	client := &oauthx.Client{HTTP: oauthHTTPClient}
	token, err := client.Exchange(r.Context(), p, code, st.RedirectURI, st.Verifier)
	if err != nil {
		s.oauthDone(w, r, st, "oauth_failed")
		return
	}
	ident, err := client.FetchIdentity(r.Context(), p, token)
	if err != nil || ident.Subject == "" {
		s.oauthDone(w, r, st, "oauth_failed")
		return
	}
	if st.Mode == oauthModeLink {
		s.oauthLinkCallback(w, r, st, ident)
		return
	}
	s.oauthLoginCallback(w, r, st, ident)
}

// oauthDone redirects with an error: to /login for sign-in, back to the page for linking.
func (s *UserService) oauthDone(w http.ResponseWriter, r *http.Request, st data.OAuthState, code string) {
	if st.Mode == oauthModeLink {
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, withQuery(safeRedirect(st.Redirect, oauthDefaultLink), "oauth_error", code), http.StatusFound)
		return
	}
	oauthFailRedirect(w, r, code)
}

func withQuery(path, k, v string) string {
	u, err := url.Parse(path)
	if err != nil {
		return "/"
	}
	q := u.Query()
	q.Set(k, v)
	u.RawQuery = q.Encode()
	return u.String()
}

func (s *UserService) oauthLinkCallback(w http.ResponseWriter, r *http.Request, st data.OAuthState, id *oauthx.Identity) {
	back := safeRedirect(st.Redirect, oauthDefaultLink)
	var u data.User
	if st.UserID <= 0 || s.DB.First(&u, st.UserID).Error != nil || u.Status != 1 {
		s.oauthDone(w, r, st, "oauth_failed")
		return
	}
	var existing data.OAuthIdentity
	err := s.DB.Where("provider = ? AND subject = ?", id.Provider, id.Subject).First(&existing).Error
	switch {
	case err == nil && existing.UserID == u.ID:
		// already linked to this account: idempotent
	case err == nil:
		s.oauthDone(w, r, st, "oauth_already_linked") // belongs to another account
		return
	case !errors.Is(err, gorm.ErrRecordNotFound):
		s.oauthDone(w, r, st, "oauth_failed")
		return
	default:
		rec := newIdentityRecord(u.ID, id)
		if cerr := s.DB.Create(&rec).Error; cerr != nil {
			// (user, provider) already linked to a different external account, or a race
			s.oauthDone(w, r, st, "oauth_already_linked")
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, withQuery(back, "oauth_linked", id.Provider), http.StatusFound)
}

func newIdentityRecord(uid int64, id *oauthx.Identity) data.OAuthIdentity {
	now := time.Now()
	return data.OAuthIdentity{
		UserID: uid, Provider: id.Provider, Subject: data.ClipString(id.Subject, 191),
		Login: data.ClipString(id.Login, 128), Email: data.ClipString(id.Email, 128),
		DisplayName: data.ClipString(firstNonEmpty(id.Login, firstNonEmpty(id.Name, id.Email)), 128),
		CreatedAt:   now, LastLoginAt: &now,
	}
}

func (s *UserService) oauthLoginCallback(w http.ResponseWriter, r *http.Request, st data.OAuthState, id *oauthx.Identity) {
	redirectTo := safeRedirect(st.Redirect, "/")

	var ident data.OAuthIdentity
	err := s.DB.Where("provider = ? AND subject = ?", id.Provider, id.Subject).First(&ident).Error
	var u data.User
	switch {
	case err == nil:
		if s.DB.First(&u, ident.UserID).Error != nil {
			oauthFailRedirect(w, r, "oauth_failed")
			return
		}
		now := time.Now()
		_ = s.DB.Model(&data.OAuthIdentity{}).Where("id = ?", ident.ID).Updates(map[string]any{
			"last_login_at": now, "login": data.ClipString(id.Login, 128),
		}).Error
	case errors.Is(err, gorm.ErrRecordNotFound):
		var code string
		u, code = s.oauthSignUp(id)
		if code != "" {
			oauthFailRedirect(w, r, code)
			return
		}
	default:
		oauthFailRedirect(w, r, "oauth_failed")
		return
	}
	s.oauthSignIn(w, r, u, id.Provider, redirectTo)
}

// oauthSignIn turns an authenticated user into the SPA redirect (MFA step or session).
func (s *UserService) oauthSignIn(w http.ResponseWriter, r *http.Request, u data.User, provider, redirectTo string) {
	if u.Status != 1 {
		oauthFailRedirect(w, r, "oauth_disabled")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if m := s.altMFAProvider(); m != nil {
		tok, required, err := m.oauthMFAChallenge(u.ID)
		if err != nil {
			oauthFailRedirect(w, r, "oauth_failed")
			return
		}
		if required {
			frag := url.Values{}
			frag.Set("mfaToken", tok)
			frag.Set("redirect", redirectTo)
			http.Redirect(w, r, "/login/callback#"+frag.Encode(), http.StatusFound)
			return
		}
	}
	buf := newBufferedResponse()
	s.finishLogin(buf, r, u, "oauth:"+provider)
	code, _, d := buf.envelope()
	if code != bizerr.Success || d == nil {
		if code == bizerr.Forbidden {
			oauthFailRedirect(w, r, "oauth_disabled")
		} else {
			oauthFailRedirect(w, r, "oauth_failed")
		}
		return
	}
	token, _ := d["token"].(string)
	exp, _ := d["expiresAt"].(string)
	if token == "" {
		oauthFailRedirect(w, r, "oauth_failed")
		return
	}
	buf.copyHeadersTo(w)
	frag := url.Values{}
	frag.Set("token", token)
	frag.Set("expiresAt", exp)
	frag.Set("redirect", redirectTo)
	http.Redirect(w, r, "/login/callback#"+frag.Encode(), http.StatusFound)
}

// oauthSignUp creates the local user + billing account + identity for a first OAuth login.
// It never links to an existing local account by email.
func (s *UserService) oauthSignUp(id *oauthx.Identity) (data.User, string) {
	if !id.EmailVerified || id.Email == "" || len(id.Email) > 128 || !strings.Contains(id.Email, "@") {
		return data.User{}, "oauth_email_unverified"
	}
	var n int64
	if s.DB.Model(&data.User{}).Where("LOWER(email) = ?", id.Email).Count(&n).Error != nil {
		return data.User{}, "oauth_failed"
	}
	if n > 0 {
		return data.User{}, "oauth_email_exists"
	}
	pw, err := randToken(32)
	if err != nil {
		return data.User{}, "oauth_failed"
	}
	base := oauthUsernameBase(id)
	for attempt := 0; attempt < 12; attempt++ {
		name, err := s.freeUsername(base, attempt)
		if err != nil {
			return data.User{}, "oauth_failed"
		}
		now := time.Now()
		u := data.User{
			Username: name, Email: id.Email, PasswordHash: unusablePasswordPrefix + pw,
			DisplayName: data.ClipString(firstNonEmpty(id.Name, firstNonEmpty(id.Login, name)), 128),
			Role:        "employee", Status: 1, CreatedAt: now, UpdatedAt: now,
		}
		txErr := s.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&u).Error; err != nil {
				return err
			}
			if err := tx.Create(&data.BillingAccount{UserID: u.ID, Balance: 0, Currency: "USD", UpdatedAt: now}).Error; err != nil {
				return err
			}
			rec := newIdentityRecord(u.ID, id)
			return tx.Create(&rec).Error
		})
		if txErr == nil {
			return u, ""
		}
		// Lost a race? Someone created the identity (double callback) or the email meanwhile.
		var ex data.OAuthIdentity
		if s.DB.Where("provider = ? AND subject = ?", id.Provider, id.Subject).First(&ex).Error == nil {
			var eu data.User
			if s.DB.First(&eu, ex.UserID).Error == nil {
				return eu, ""
			}
		}
		if s.DB.Model(&data.User{}).Where("LOWER(email) = ?", id.Email).Count(&n).Error == nil && n > 0 {
			return data.User{}, "oauth_email_exists"
		}
		// otherwise: username collision, try the next candidate
	}
	return data.User{}, "oauth_failed"
}

var reservedUsernames = map[string]bool{"admin": true, "root": true, "system": true, "administrator": true, "support": true}

func oauthUsernameBase(id *oauthx.Identity) string {
	var b strings.Builder
	for _, r := range firstNonEmpty(id.Login, strings.SplitN(id.Email, "@", 2)[0]) {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.' {
			b.WriteRune(r)
		}
	}
	base := b.String()
	if len(base) > 40 {
		base = base[:40]
	}
	if len(base) < 3 {
		base += "_user"
	}
	return base
}

// freeUsername returns base for attempt 0, base-2.. for small attempts, then a random suffix.
func (s *UserService) freeUsername(base string, attempt int) (string, error) {
	for i := attempt; i < attempt+40; i++ {
		cand := base
		switch {
		case i == 0:
		case i < 9:
			cand = base + "-" + string(rune('1'+i))
		default:
			rb := make([]byte, 3)
			if _, err := rand.Read(rb); err != nil {
				return "", err
			}
			cand = base + "-" + hex.EncodeToString(rb)
		}
		if reservedUsernames[strings.ToLower(cand)] {
			continue
		}
		var n int64
		if err := s.DB.Model(&data.User{}).Where("LOWER(username) = ?", strings.ToLower(cand)).Count(&n).Error; err != nil {
			return "", err
		}
		if n == 0 {
			return cand, nil
		}
	}
	return "", errors.New("no free username")
}

// demoOff: OAuth is disabled in demo mode (GET routes would otherwise create users).
func demoOff(r *http.Request) bool { return altDemoEnabled() }

// altRateLimitQuiet is altRateLimit for redirect endpoints: it only reports allow/deny.
func altRateLimitQuiet(r *http.Request, key string, rpm int64) bool {
	return altRateAllow(r, key, rpm)
}

// altMFAOverride is a test seam; production resolves the hook from *UserService (auth-core).
var altMFAOverride altMFA

func (s *UserService) altMFAProvider() altMFA {
	if altMFAOverride != nil {
		return altMFAOverride
	}
	if m, ok := any(s).(altMFA); ok {
		return m
	}
	return nil
}
