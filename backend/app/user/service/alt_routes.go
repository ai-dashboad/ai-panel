package service

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/demo"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/oauthx"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

// Alternative login methods (passkeys, QR login, OAuth). Owner: auth-alt.
//
// Every successful login ends in s.finishLogin(w, r, u, method). Nothing here signs tokens.

// altSettingsDB is set by registerAltRoutes so package-level helpers (passkey/OAuth
// public URL, OAuth credentials) can resolve DB-first system settings.
var altSettingsDB *gorm.DB

// registerAltRoutes registers passkey, QR-login and OAuth routes. Owner: auth-alt.
func (s *UserService) registerAltRoutes(mux *http.ServeMux) {
	altSettingsDB = s.DB
	// passkeys: anonymous login ceremony + authenticated management
	mux.HandleFunc("POST /api/v1/auth/passkey/login/begin", s.passkeyLoginBegin)
	mux.HandleFunc("POST /api/v1/auth/passkey/login/finish", s.passkeyLoginFinish)
	mux.HandleFunc("POST /api/v1/users/me/passkeys/register/begin", mw.UserOnly(s.passkeyRegisterBegin))
	mux.HandleFunc("POST /api/v1/users/me/passkeys/register/finish", mw.UserOnly(s.passkeyRegisterFinish))
	mux.HandleFunc("DELETE /api/v1/users/me/passkeys/{id}", mw.UserOnly(s.passkeyDelete))

	// QR login: anonymous requester (create/status), authenticated approver (scan/approve/deny)
	mux.HandleFunc("POST /api/v1/auth/qr/create", s.qrCreate)
	mux.HandleFunc("GET /api/v1/auth/qr/status", s.qrStatus)
	mux.HandleFunc("POST /api/v1/auth/qr/scan", mw.UserOnly(s.qrScan))
	mux.HandleFunc("POST /api/v1/auth/qr/approve", mw.UserOnly(s.qrApprove))
	mux.HandleFunc("POST /api/v1/auth/qr/deny", mw.UserOnly(s.qrDeny))

	// OAuth: browser redirects (anonymous) + link management (authenticated)
	mux.HandleFunc("GET /api/v1/auth/oauth/{provider}/start", s.oauthStart)
	mux.HandleFunc("GET /api/v1/auth/oauth/{provider}/callback", s.oauthCallback)
	mux.HandleFunc("POST /api/v1/users/me/oauth/{provider}/link/start", mw.UserOnly(s.oauthLinkStart))
	mux.HandleFunc("DELETE /api/v1/users/me/oauth/{provider}", mw.UserOnly(s.oauthUnlink))
}

// altCapabilities feeds GET /api/v1/auth/config. Owner: auth-alt.
// oauth items are {"id":"github","name":"GitHub"}; only providers with credentials configured.
// Everything is off in demo mode (the demo instance is read-only and must not create users).
func (s *UserService) altCapabilities() (passkey, qr bool, oauth []map[string]string) {
	if demo.Enabled() {
		return false, false, nil
	}
	passkey = passkeyAvailable()
	qr = system.QrLoginEnabled(s.DB)
	provs := oauthProviders()
	for _, id := range oauthx.SortedIDs(provs) {
		oauth = append(oauth, map[string]string{"id": id, "name": provs[id].Name})
	}
	return passkey, qr, oauth
}

// listPasskeys returns the user's passkeys for GET /users/me/security:
// [{id,name,createdAt,lastUsedAt}]. Never returns nil.
func (s *UserService) listPasskeys(uid int64) []map[string]any {
	out := []map[string]any{}
	var rows []data.PasskeyCredential
	if err := s.DB.Where("user_id = ?", uid).Order("id").Find(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		var last any
		if r.LastUsedAt != nil {
			last = r.LastUsedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, map[string]any{
			"id": r.ID, "name": r.Name,
			"createdAt":  r.CreatedAt.UTC().Format(time.RFC3339),
			"lastUsedAt": last,
		})
	}
	return out
}

// listOAuthLinks returns the user's linked identities for GET /users/me/security:
// [{provider,displayName,linkedAt}]. Never returns nil.
func (s *UserService) listOAuthLinks(uid int64) []map[string]any {
	out := []map[string]any{}
	var rows []data.OAuthIdentity
	if err := s.DB.Where("user_id = ?", uid).Order("id").Find(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out = append(out, map[string]any{
			"provider": r.Provider, "displayName": r.DisplayName,
			"linkedAt": r.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out
}

// ---- hooks that auth-core may implement (all optional; detected with a type assertion) ----

// altMFA is implemented by auth-core (method on *UserService) so OAuth sign-in honours TOTP:
// when the account has TOTP enabled it returns required=true and the signed 5-minute mfaToken
// (same token POST /auth/mfa/verify accepts). Without it OAuth logins skip MFA.
type altMFA interface {
	oauthMFAChallenge(uid int64) (mfaToken string, required bool, err error)
}

// altReauth is implemented by auth-core for accounts WITHOUT a password: enabled reports whether
// the user has TOTP set up, ok whether code is a valid current code / recovery code.
type altReauth interface {
	verifyReauthTOTP(uid int64, code string) (enabled bool, ok bool)
}

// ---- small helpers shared by passkey.go / qr_login.go / oauth.go ----

// unusablePasswordPrefix marks password hashes that can never match (OAuth-created accounts).
const unusablePasswordPrefix = "!unusable$"

// hasUsablePassword reports whether the account can sign in with a password. auth-core's
// /users/me/security (hasPassword) and re-auth checks should use it.
func hasUsablePassword(hash string) bool {
	return hash != "" && !strings.HasPrefix(hash, unusablePasswordPrefix)
}

const altTooManyRequests = 429 // contract: code 429 + data.retryAfter

func altOK(w http.ResponseWriter, v any) { response.WriteOK(w, v) }

func altFail(w http.ResponseWriter, code int, msg string) {
	response.WriteFail(w, 200, code, msg)
}

// altBlockedInDemo rejects write flows in demo mode (defence in depth; pkg/demo already blocks
// mutating /api requests, but GET /auth/oauth/... would otherwise create users).
func altBlockedInDemo(w http.ResponseWriter) bool {
	if demo.Enabled() {
		altFail(w, bizerr.Forbidden, "Not available in demo mode")
		return true
	}
	return false
}

func altDecode(w http.ResponseWriter, r *http.Request, v any, maxBytes int64) bool {
	if maxBytes <= 0 {
		maxBytes = 1 << 16
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	if err == nil && len(bytes.TrimSpace(body)) == 0 {
		body = []byte("{}")
	}
	if err != nil || json.Unmarshal(body, v) != nil {
		altFail(w, bizerr.ParamError, "Invalid body")
		return false
	}
	return true
}

// altRateLimit admits one event for key against rpm requests per rolling minute (shared
// pkg/ratelimit backend, so Redis-backed in clusters). On denial it writes the contract's
// {code:429,data:{retryAfter}} response and returns false.
func altRateLimit(w http.ResponseWriter, r *http.Request, key string, rpm int64) bool {
	lease, den := ratelimit.Active().Acquire(r.Context(),
		[]ratelimit.Subject{{ID: key, Limits: ratelimit.Limits{RPM: rpm}}}, 0)
	if den != nil {
		if den.Reason == ratelimit.ReasonUnavailable {
			altFail(w, bizerr.ServiceUnavailable, "Rate limiter unavailable")
			return false
		}
		retry := int64(den.RetryAfter.Seconds()) + 1
		if retry < 1 {
			retry = 1
		}
		w.Header().Set("Retry-After", strconv.FormatInt(retry, 10))
		body := response.Fail(altTooManyRequests, "Too many requests")
		body.Data = map[string]any{"retryAfter": retry}
		response.Write(w, 200, body)
		return false
	}
	lease.Release()
	return true
}

// altRateAllow is the quiet variant (redirect endpoints): reports allow/deny only.
func altRateAllow(r *http.Request, key string, rpm int64) bool {
	lease, den := ratelimit.Active().Acquire(r.Context(),
		[]ratelimit.Subject{{ID: key, Limits: ratelimit.Limits{RPM: rpm}}}, 0)
	if den != nil {
		return false
	}
	lease.Release()
	return true
}

func altDemoEnabled() bool { return demo.Enabled() }

// altClientIP is the caller's IP. X-Forwarded-For / X-Real-IP are honoured only when the TCP peer
// is a private/loopback address (i.e. our own reverse proxy), taking the right-most public hop.
func altClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	if peer != nil && (peer.IsLoopback() || peer.IsPrivate() || peer.IsLinkLocalUnicast()) {
		if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
			parts := strings.Split(xf, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				ip := net.ParseIP(strings.TrimSpace(parts[i]))
				if ip != nil && !ip.IsPrivate() && !ip.IsLoopback() {
					return ip.String()
				}
			}
		}
		if xr := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); xr != nil {
			return xr.String()
		}
	}
	if peer != nil {
		return peer.String()
	}
	return host
}

// altParseUA reduces a User-Agent to a browser and OS family for display ("Chrome", "macOS").
func altParseUA(ua string) (browser, osName string) {
	l := strings.ToLower(ua)
	switch {
	case strings.Contains(l, "edg/") || strings.Contains(l, "edge/"):
		browser = "Edge"
	case strings.Contains(l, "opr/") || strings.Contains(l, "opera"):
		browser = "Opera"
	case strings.Contains(l, "firefox/") || strings.Contains(l, "fxios"):
		browser = "Firefox"
	case strings.Contains(l, "chrome/") || strings.Contains(l, "crios"):
		browser = "Chrome"
	case strings.Contains(l, "safari/"):
		browser = "Safari"
	case strings.Contains(l, "curl/"):
		browser = "curl"
	default:
		browser = "Unknown"
	}
	switch {
	case strings.Contains(l, "iphone") || strings.Contains(l, "ipad") || strings.Contains(l, "ios"):
		osName = "iOS"
	case strings.Contains(l, "android"):
		osName = "Android"
	case strings.Contains(l, "windows"):
		osName = "Windows"
	case strings.Contains(l, "mac os x") || strings.Contains(l, "macintosh"):
		osName = "macOS"
	case strings.Contains(l, "cros"):
		osName = "ChromeOS"
	case strings.Contains(l, "linux") || strings.Contains(l, "x11"):
		osName = "Linux"
	default:
		osName = "Unknown"
	}
	return browser, osName
}

// randToken returns n random bytes as unpadded base64url.
func randToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// hashToken is hex(sha256(v)); used to store bearer secrets (QR codes, session ids) at rest.
func hashToken(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

// altPublicURL is the configured public origin (system settings, then AI_PANEL_PUBLIC_URL);
// nil when unset/invalid.
func altPublicURL() *url.URL {
	raw := system.PublicBaseURL(altSettingsDB)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil
	}
	return &url.URL{Scheme: u.Scheme, Host: u.Host}
}

// altBaseURL is the external base URL: AI_PANEL_PUBLIC_URL, else the request's own origin.
func altBaseURL(r *http.Request) string {
	if u := altPublicURL(); u != nil {
		return u.String()
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// bufferedResponse captures what finishLogin writes so a caller can reshape it (QR adds state,
// OAuth turns it into a redirect) without ever signing a token itself.
type bufferedResponse struct {
	mu     sync.Mutex
	header http.Header
	status int
	body   bytes.Buffer
}

func newBufferedResponse() *bufferedResponse {
	return &bufferedResponse{header: http.Header{}, status: 200}
}
func (b *bufferedResponse) Header() http.Header  { return b.header }
func (b *bufferedResponse) WriteHeader(code int) { b.status = code }
func (b *bufferedResponse) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.body.Write(p)
}

// envelope decodes the {code,message,data} body.
func (b *bufferedResponse) envelope() (code int, message string, d map[string]any) {
	var env struct {
		Code    int            `json:"code"`
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(b.body.Bytes(), &env); err != nil {
		return bizerr.InternalError, "bad response", nil
	}
	return env.Code, env.Message, env.Data
}

// copyHeadersTo copies headers set by finishLogin (e.g. cookies) to the real writer.
func (b *bufferedResponse) copyHeadersTo(w http.ResponseWriter) {
	for k, vs := range b.header {
		if strings.EqualFold(k, "Content-Length") || strings.EqualFold(k, "Content-Type") {
			continue
		}
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
}
