package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/secretbox"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// Passkeys (WebAuthn). Owner: auth-alt.
//
// Ceremony sessions live in t_auth_challenge (server side, 5 minutes, single use: the row is
// deleted atomically when consumed, so a replayed finish is rejected even across nodes).

const (
	passkeyChallengeTTL = 5 * time.Minute
	passkeyMaxPerUser   = 10

	challengeKindRegister = "passkey_register"
	challengeKindLogin    = "passkey_login"
	// challenge UserID sentinel for a username login for an account that has no passkeys: the
	// options look like a real one (anti enumeration) but finish always fails.
	challengeFakeUser = -1
)

// passkeyAvailable: WebAuthn needs a stable origin. AI_PANEL_PUBLIC_URL must be https (browsers
// refuse WebAuthn on plain http) except for localhost development.
func passkeyAvailable() bool {
	u := altPublicURL()
	if u == nil {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	h := u.Hostname()
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

var (
	waMu    sync.Mutex
	waCache = map[string]*webauthn.WebAuthn{}
)

func altWebAuthn() (*webauthn.WebAuthn, error) {
	if !passkeyAvailable() {
		return nil, errors.New("passkeys disabled")
	}
	u := altPublicURL()
	key := u.String()
	waMu.Lock()
	defer waMu.Unlock()
	if w, ok := waCache[key]; ok {
		return w, nil
	}
	w, err := webauthn.New(&webauthn.Config{
		RPDisplayName: "AI Panel",
		RPID:          u.Hostname(),
		RPOrigins:     []string{u.String()},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementPreferred,
			UserVerification: protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{
			Login:        webauthn.TimeoutConfig{Enforce: true, Timeout: passkeyChallengeTTL, TimeoutUVD: passkeyChallengeTTL},
			Registration: webauthn.TimeoutConfig{Enforce: true, Timeout: passkeyChallengeTTL, TimeoutUVD: passkeyChallengeTTL},
		},
	})
	if err != nil {
		return nil, err
	}
	waCache[key] = w
	return w, nil
}

// waUser adapts a local user to webauthn.User.
type waUser struct {
	handle  []byte
	name    string
	display string
	creds   []webauthn.Credential
}

func (u *waUser) WebAuthnID() []byte                         { return u.handle }
func (u *waUser) WebAuthnName() string                       { return u.name }
func (u *waUser) WebAuthnDisplayName() string                { return u.display }
func (u *waUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func decodeCred(row data.PasskeyCredential) (webauthn.Credential, bool) {
	var c webauthn.Credential
	if json.Unmarshal([]byte(row.CredentialJSON), &c) != nil {
		return c, false
	}
	if row.SignCount >= 0 && row.SignCount <= 0xFFFFFFFF {
		c.Authenticator.SignCount = uint32(row.SignCount) // the column is the authority
	}
	return c, true
}

// loadWAUser builds the webauthn.User (with all credentials) for a local user.
func (s *UserService) loadWAUser(u data.User) (*waUser, []data.PasskeyCredential, error) {
	var rows []data.PasskeyCredential
	if err := s.DB.Where("user_id = ?", u.ID).Order("id").Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	wu := &waUser{name: u.Username, display: firstNonEmpty(u.DisplayName, u.Username)}
	for _, r := range rows {
		c, ok := decodeCred(r)
		if !ok {
			continue
		}
		wu.creds = append(wu.creds, c)
		if wu.handle == nil {
			if h, err := base64.RawURLEncoding.DecodeString(r.UserHandle); err == nil {
				wu.handle = h
			}
		}
	}
	return wu, rows, nil
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// ---- challenge sessions ----

type challengeData struct {
	SD   webauthn.SessionData `json:"sd"`
	Name string               `json:"name,omitempty"`
}

func (s *UserService) saveChallenge(kind string, uid int64, cd challengeData) (string, error) {
	id, err := randToken(32)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(cd)
	if err != nil {
		return "", err
	}
	now := time.Now()
	// opportunistic cleanup keeps the table tiny
	_ = s.DB.Where("expires_at < ?", now).Delete(&data.AuthChallenge{}).Error
	row := data.AuthChallenge{
		TokenHash: hashToken(id), Kind: kind, UserID: uid, Data: string(raw),
		ExpiresAt: now.Add(passkeyChallengeTTL), CreatedAt: now,
	}
	if err := s.DB.Create(&row).Error; err != nil {
		return "", err
	}
	return id, nil
}

var errChallenge = errors.New("challenge invalid, expired or already used")

// takeChallenge atomically consumes a session. The row is deleted whether or not the ceremony
// later succeeds, so a challenge can never be tried twice.
func (s *UserService) takeChallenge(kind, sessionID string) (*data.AuthChallenge, *challengeData, error) {
	if sessionID == "" || len(sessionID) > 128 {
		return nil, nil, errChallenge
	}
	var row data.AuthChallenge
	if err := s.DB.Where("token_hash = ? AND kind = ?", hashToken(sessionID), kind).First(&row).Error; err != nil {
		return nil, nil, errChallenge
	}
	res := s.DB.Where("id = ?", row.ID).Delete(&data.AuthChallenge{})
	if res.Error != nil || res.RowsAffected != 1 {
		return nil, nil, errChallenge // lost the race to another request
	}
	if time.Now().After(row.ExpiresAt) {
		return nil, nil, errChallenge
	}
	var cd challengeData
	if json.Unmarshal([]byte(row.Data), &cd) != nil {
		return nil, nil, errChallenge
	}
	return &row, &cd, nil
}

// ---- registration (authenticated) ----

func (s *UserService) passkeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	if altBlockedInDemo(w) {
		return
	}
	uid, _ := mw.UserID(r.Context())
	wa, err := altWebAuthn()
	if err != nil {
		altFail(w, bizerr.ServiceUnavailable, "Passkeys are not available (AI_PANEL_PUBLIC_URL not set)")
		return
	}
	if !altRateLimit(w, r, "pk:reg:"+strconv.FormatInt(uid, 10), 20) {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if !altDecode(w, r, &req, 0) {
		return
	}
	var u data.User
	if err := s.DB.First(&u, uid).Error; err != nil {
		altFail(w, bizerr.NotFound, "User not found")
		return
	}
	wu, rows, err := s.loadWAUser(u)
	if err != nil {
		altFail(w, bizerr.InternalError, "Internal error")
		return
	}
	if len(rows) >= passkeyMaxPerUser {
		altFail(w, bizerr.Conflict, "Passkey limit reached")
		return
	}
	if wu.handle == nil { // first passkey: mint a random, PII-free user handle
		h := make([]byte, 32)
		if _, err := rand.Read(h); err != nil {
			altFail(w, bizerr.InternalError, "Internal error")
			return
		}
		wu.handle = h
	}
	creation, sd, err := wa.BeginRegistration(wu,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementPreferred),
		webauthn.WithExclusions(webauthn.Credentials(wu.creds).CredentialDescriptors()),
	)
	if err != nil {
		altFail(w, bizerr.InternalError, "Could not start registration")
		return
	}
	sd.Expires = time.Now().Add(passkeyChallengeTTL)
	sid, err := s.saveChallenge(challengeKindRegister, uid, challengeData{SD: *sd, Name: data.ClipString(strings.TrimSpace(req.Name), 100)})
	if err != nil {
		altFail(w, bizerr.InternalError, "Internal error")
		return
	}
	altOK(w, map[string]any{"sessionId": sid, "options": creation})
}

func (s *UserService) passkeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
	if altBlockedInDemo(w) {
		return
	}
	uid, _ := mw.UserID(r.Context())
	wa, err := altWebAuthn()
	if err != nil {
		altFail(w, bizerr.ServiceUnavailable, "Passkeys are not available (AI_PANEL_PUBLIC_URL not set)")
		return
	}
	var req struct {
		SessionID  string          `json:"sessionId"`
		Name       string          `json:"name"`
		Credential json.RawMessage `json:"credential"`
	}
	if !altDecode(w, r, &req, 1<<17) {
		return
	}
	row, cd, err := s.takeChallenge(challengeKindRegister, req.SessionID)
	if err != nil || row.UserID != uid {
		altFail(w, bizerr.ParamError, "Challenge invalid, expired or already used")
		return
	}
	var u data.User
	if err := s.DB.First(&u, uid).Error; err != nil {
		altFail(w, bizerr.NotFound, "User not found")
		return
	}
	wu, _, err := s.loadWAUser(u)
	if err != nil {
		altFail(w, bizerr.InternalError, "Internal error")
		return
	}
	wu.handle = cd.SD.UserID // the handle minted at begin (== existing one for later passkeys)
	parsed, err := protocol.ParseCredentialCreationResponseBytes(req.Credential)
	if err != nil {
		altFail(w, bizerr.ParamError, "Invalid credential")
		return
	}
	cred, err := wa.CreateCredential(wu, cd.SD, parsed)
	if err != nil {
		altFail(w, bizerr.ParamError, "Passkey registration failed")
		return
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		altFail(w, bizerr.InternalError, "Internal error")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = cd.Name
	}
	if name == "" {
		name = "Passkey"
	}
	rec := data.PasskeyCredential{
		UserID: uid, CredentialID: b64(cred.ID), UserHandle: b64(cd.SD.UserID),
		Name: data.ClipString(name, 100), CredentialJSON: string(raw),
		SignCount: int64(cred.Authenticator.SignCount), CreatedAt: time.Now(),
	}
	if err := s.DB.Create(&rec).Error; err != nil {
		altFail(w, bizerr.Conflict, "Passkey already registered")
		return
	}
	altOK(w, map[string]any{"id": rec.ID})
}

// ---- deletion (authenticated, re-authenticated) ----

func (s *UserService) passkeyDelete(w http.ResponseWriter, r *http.Request) {
	if altBlockedInDemo(w) {
		return
	}
	uid, _ := mw.UserID(r.Context())
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		altFail(w, bizerr.NotFound, "Passkey not found")
		return
	}
	if !altRateLimit(w, r, "pk:del:"+strconv.FormatInt(uid, 10), 10) {
		return
	}
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !altDecode(w, r, &req, 0) {
		return
	}
	var u data.User
	if err := s.DB.First(&u, uid).Error; err != nil {
		altFail(w, bizerr.NotFound, "User not found")
		return
	}
	var row data.PasskeyCredential
	if err := s.DB.Where("id = ? AND user_id = ?", id, uid).First(&row).Error; err != nil {
		altFail(w, bizerr.NotFound, "Passkey not found")
		return
	}
	// Re-authentication: password when the account has one, otherwise TOTP when enabled.
	if hasUsablePassword(u.PasswordHash) {
		if req.Password == "" || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
			altFail(w, bizerr.Unauthorized, "Invalid password")
			return
		}
	} else if v, ok := any(s).(altReauth); ok {
		if enabled, good := v.verifyReauthTOTP(uid, req.Code); enabled && !good {
			altFail(w, bizerr.Unauthorized, "Invalid code")
			return
		}
	}
	// never remove the last way to sign in (checked under the user row lock)
	err = s.removeLoginMethod(uid, func(tx *gorm.DB) (bool, error) {
		res := tx.Where("id = ? AND user_id = ?", row.ID, uid).Delete(&data.PasskeyCredential{})
		return res.RowsAffected > 0, res.Error
	})
	switch {
	case errors.Is(err, errLastMethod):
		altFail(w, bizerr.Conflict, "Cannot remove your only sign-in method")
		return
	case errors.Is(err, errNotFound):
		altFail(w, bizerr.NotFound, "Passkey not found")
		return
	case err != nil:
		altFail(w, bizerr.InternalError, "Internal error")
		return
	}
	altOK(w, map[string]any{"ok": true})
}

// ---- login (anonymous) ----

func (s *UserService) passkeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	if altBlockedInDemo(w) {
		return
	}
	wa, err := altWebAuthn()
	if err != nil {
		altFail(w, bizerr.ServiceUnavailable, "Passkeys are not available (AI_PANEL_PUBLIC_URL not set)")
		return
	}
	if !altRateLimit(w, r, "pk:begin:"+altClientIP(r), 30) {
		return
	}
	var req struct {
		UsernameOrEmail string `json:"usernameOrEmail"`
	}
	if !altDecode(w, r, &req, 0) {
		return
	}
	name := strings.TrimSpace(req.UsernameOrEmail)
	uv := webauthn.WithUserVerification(protocol.VerificationRequired)

	var (
		assertion *protocol.CredentialAssertion
		sd        *webauthn.SessionData
		uid       int64
	)
	if name == "" {
		assertion, sd, err = wa.BeginDiscoverableLogin(uv)
	} else {
		var u data.User
		var wu *waUser
		if len(name) <= 128 && s.DB.Where("username = ? OR email = ?", name, name).First(&u).Error == nil {
			if x, _, lerr := s.loadWAUser(u); lerr == nil && len(x.creds) > 0 && x.handle != nil {
				wu, uid = x, u.ID
			}
		}
		if wu == nil { // unknown user / no passkeys: indistinguishable decoy
			wu, uid = decoyUser(name), challengeFakeUser
		}
		assertion, sd, err = wa.BeginLogin(wu, uv)
	}
	if err != nil {
		altFail(w, bizerr.InternalError, "Could not start login")
		return
	}
	sd.Expires = time.Now().Add(passkeyChallengeTTL)
	sid, err := s.saveChallenge(challengeKindLogin, uid, challengeData{SD: *sd})
	if err != nil {
		altFail(w, bizerr.InternalError, "Internal error")
		return
	}
	altOK(w, map[string]any{"sessionId": sid, "options": assertion})
}

// decoyUser fabricates a stable per-name fake account with one fake credential so that
// "username has no passkeys" and "username does not exist" look like "username has a passkey".
func decoyUser(name string) *waUser {
	m := hmac.New(sha256.New, altSecretKey("passkey-decoy"))
	m.Write([]byte(strings.ToLower(name)))
	sum := m.Sum(nil)
	return &waUser{
		handle: sum, name: "decoy", display: "decoy",
		creds: []webauthn.Credential{{ID: sum, PublicKey: sum}},
	}
}

var (
	altKeyOnce sync.Once
	altKeyRnd  []byte
)

// altSecretKey derives a server-side HMAC key for purpose. It uses the instance secret
// (AI_PANEL_SECRET_KEY / JWT_SECRET) so every node agrees; without one it falls back to a random
// per-process key (single node development).
func altSecretKey(purpose string) []byte {
	material, _ := secretbox.KeyMaterial()
	if material == "" {
		altKeyOnce.Do(func() {
			altKeyRnd = make([]byte, 32)
			_, _ = rand.Read(altKeyRnd)
		})
		material = string(altKeyRnd)
	}
	m := hmac.New(sha256.New, []byte(material))
	m.Write([]byte("ai-panel/auth-alt/" + purpose))
	return m.Sum(nil)
}

func (s *UserService) passkeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	if altBlockedInDemo(w) {
		return
	}
	wa, err := altWebAuthn()
	if err != nil {
		altFail(w, bizerr.ServiceUnavailable, "Passkeys are not available (AI_PANEL_PUBLIC_URL not set)")
		return
	}
	if !altRateLimit(w, r, "pk:finish:"+altClientIP(r), 30) {
		return
	}
	var req struct {
		SessionID  string          `json:"sessionId"`
		Credential json.RawMessage `json:"credential"`
	}
	if !altDecode(w, r, &req, 1<<17) {
		return
	}
	row, cd, err := s.takeChallenge(challengeKindLogin, req.SessionID)
	if err != nil {
		altFail(w, bizerr.ParamError, "Challenge invalid, expired or already used")
		return
	}
	fail := func() { altFail(w, bizerr.Unauthorized, "Passkey verification failed") }
	if row.UserID == challengeFakeUser {
		fail()
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(req.Credential)
	if err != nil {
		fail()
		return
	}

	var (
		cred   *webauthn.Credential
		userID int64
	)
	if row.UserID > 0 {
		var u data.User
		if s.DB.First(&u, row.UserID).Error != nil {
			fail()
			return
		}
		wu, _, lerr := s.loadWAUser(u)
		if lerr != nil {
			fail()
			return
		}
		cred, err = wa.ValidateLogin(wu, cd.SD, parsed)
		userID = u.ID
	} else {
		var owner int64
		handler := func(rawID, userHandle []byte) (webauthn.User, error) {
			var pk data.PasskeyCredential
			if err := s.DB.Where("credential_id = ?", b64(rawID)).First(&pk).Error; err != nil {
				return nil, errors.New("unknown credential")
			}
			if pk.UserHandle != b64(userHandle) {
				return nil, errors.New("user handle mismatch")
			}
			var u data.User
			if err := s.DB.First(&u, pk.UserID).Error; err != nil {
				return nil, errors.New("unknown user")
			}
			wu, _, lerr := s.loadWAUser(u)
			if lerr != nil {
				return nil, lerr
			}
			wu.handle = userHandle
			owner = u.ID
			return wu, nil
		}
		_, cred, err = wa.ValidatePasskeyLogin(handler, cd.SD, parsed)
		userID = owner
	}
	if err != nil || cred == nil || userID == 0 {
		fail()
		return
	}
	// Signature-counter rollback (cloned authenticator): refuse and do NOT advance the counter.
	if cred.Authenticator.CloneWarning {
		fail()
		return
	}
	var pk data.PasskeyCredential
	if s.DB.Where("credential_id = ? AND user_id = ?", b64(cred.ID), userID).First(&pk).Error != nil {
		fail()
		return
	}
	raw, merr := json.Marshal(cred)
	if merr != nil {
		fail()
		return
	}
	now := time.Now()
	res := s.DB.Model(&data.PasskeyCredential{}).
		Where("id = ? AND sign_count = ?", pk.ID, pk.SignCount).
		Updates(map[string]any{
			"sign_count": int64(cred.Authenticator.SignCount), "credential_json": string(raw), "last_used_at": now,
		})
	if res.Error != nil || res.RowsAffected != 1 {
		fail() // concurrent use of the same counter value
		return
	}
	var u data.User
	if err := s.DB.First(&u, userID).Error; err != nil {
		fail()
		return
	}
	s.finishLogin(w, r, u, "passkey")
}
