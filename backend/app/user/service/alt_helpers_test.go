package service

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"github.com/fxamacker/cbor/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// Helpers for the auth-alt tests (passkey, QR, OAuth). Prefixed alt* to stay clear of auth-core's.

const altTestOrigin = "https://ai.example.com"
const altTestRPID = "ai.example.com"

type altEnv struct {
	t   *testing.T
	db  *gorm.DB
	svc *UserService
	jwt *auth.Manager
	h   http.Handler
	ip  atomic.Int64
}

// altNewEnv migrates a fresh DB, mounts the service and isolates process-global state
// (rate limiter, env).
func altNewEnv(t *testing.T, db *gorm.DB) *altEnv {
	t.Helper()
	t.Setenv("AI_PANEL_PUBLIC_URL", altTestOrigin)
	t.Setenv("AI_PANEL_MODE", "")
	t.Setenv("JWT_SECRET", "alt-test-secret-not-a-real-secret")
	if _, err := data.MigrateUp(context.Background(), db, data.MigrateOptions{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ratelimit.SetBackend(ratelimit.NewMemory(ratelimit.MemoryOptions{}))
	t.Cleanup(func() {
		ratelimit.SetBackend(nil)
		oauthProvidersOverride, oauthHTTPClient, altMFAOverride = nil, nil, nil
	})
	jwt := auth.NewManager("alt-test-jwt", 1)
	svc := &UserService{DB: db, JWT: jwt}
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)
	e := &altEnv{t: t, db: db, svc: svc, jwt: jwt, h: mw.JWTOptional(jwt, db)(mux)}
	e.ip.Store(10)
	return e
}

func (e *altEnv) mkUser(name, password string) data.User {
	e.t.Helper()
	hash := unusablePasswordPrefix + "x"
	if password != "" {
		b, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
		hash = string(b)
	}
	u := data.User{Username: name, Email: name + "@example.com", PasswordHash: hash, DisplayName: name, Role: "employee", Status: 1}
	if err := e.db.Create(&u).Error; err != nil {
		e.t.Fatalf("create user: %v", err)
	}
	return u
}

func (e *altEnv) token(u data.User) string {
	tok, _, err := e.jwt.Issue(u.ID, u.Username, u.Role)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

type altResp struct {
	HTTP    int
	Code    int
	Message string
	Data    map[string]any
	Header  http.Header
	Body    string
}

func (e *altEnv) do(method, path string, body any, token string) altResp {
	return e.doFrom(method, path, body, token, "")
}

// doFrom lets a test pick the client IP (RemoteAddr) and thus the rate-limit bucket.
func (e *altEnv) doFrom(method, path string, body any, token, ip string) altResp {
	e.t.Helper()
	var rdr *bytes.Reader
	switch b := body.(type) {
	case nil:
		rdr = bytes.NewReader(nil)
	case []byte:
		rdr = bytes.NewReader(b)
	default:
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		rdr = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/120.0 Safari/537.36")
	if ip == "" {
		ip = fmt.Sprintf("198.51.100.%d", e.ip.Add(1)%250)
	}
	req.RemoteAddr = ip + ":4000"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	out := altResp{HTTP: rec.Code, Header: rec.Header(), Body: rec.Body.String()}
	var env struct {
		Code    int            `json:"code"`
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &env) == nil {
		out.Code, out.Message, out.Data = env.Code, env.Message, env.Data
	}
	return out
}

// raw returns the recorder for redirect-style endpoints.
func (e *altEnv) raw(method, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req.RemoteAddr = fmt.Sprintf("198.51.100.%d:4000", e.ip.Add(1)%250)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }

// ---- software WebAuthn authenticator (ES256, "none" attestation) ----

type softAuth struct {
	t          *testing.T
	key        *ecdsa.PrivateKey
	credID     []byte
	userHandle []byte
	counter    uint32
}

func newSoftAuth(t *testing.T) *softAuth {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 32)
	_, _ = rand.Read(id)
	return &softAuth{t: t, key: k, credID: id}
}

func b64u(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func rpHash() []byte { h := sha256.Sum256([]byte(altTestRPID)); return h[:] }

// create answers PublicKeyCredentialCreationOptions (the response `data.options`).
func (a *softAuth) create(options map[string]any) []byte {
	a.t.Helper()
	pk, _ := options["publicKey"].(map[string]any)
	challenge, _ := pk["challenge"].(string)
	user, _ := pk["user"].(map[string]any)
	if idStr, _ := user["id"].(string); idStr != "" {
		a.userHandle, _ = base64.RawURLEncoding.DecodeString(idStr)
	}
	pub := a.key.PublicKey
	xy, err := pub.Bytes() // 0x04 || X || Y
	if err != nil {
		a.t.Fatal(err)
	}
	cose, err := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: xy[1:33], -3: xy[33:65]})
	if err != nil {
		a.t.Fatal(err)
	}
	var ad bytes.Buffer
	ad.Write(rpHash())
	ad.WriteByte(0x45) // UP | UV | AT
	_ = binary.Write(&ad, binary.BigEndian, a.counter)
	ad.Write(make([]byte, 16)) // aaguid
	_ = binary.Write(&ad, binary.BigEndian, uint16(len(a.credID)))
	ad.Write(a.credID)
	ad.Write(cose)
	att, err := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": ad.Bytes()})
	if err != nil {
		a.t.Fatal(err)
	}
	cd, _ := json.Marshal(map[string]any{"type": "webauthn.create", "challenge": challenge, "origin": altTestOrigin, "crossOrigin": false})
	out, _ := json.Marshal(map[string]any{
		"id": b64u(a.credID), "rawId": b64u(a.credID), "type": "public-key",
		"response": map[string]any{"clientDataJSON": b64u(cd), "attestationObject": b64u(att)},
	})
	return out
}

// assert answers PublicKeyCredentialRequestOptions. counter is the signature counter to report.
func (a *softAuth) assert(options map[string]any, counter uint32, withHandle bool) []byte {
	a.t.Helper()
	pk, _ := options["publicKey"].(map[string]any)
	challenge, _ := pk["challenge"].(string)
	cd, _ := json.Marshal(map[string]any{"type": "webauthn.get", "challenge": challenge, "origin": altTestOrigin, "crossOrigin": false})
	var ad bytes.Buffer
	ad.Write(rpHash())
	ad.WriteByte(0x05) // UP | UV
	_ = binary.Write(&ad, binary.BigEndian, counter)
	cdh := sha256.Sum256(cd)
	digest := sha256.Sum256(append(append([]byte{}, ad.Bytes()...), cdh[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	if err != nil {
		a.t.Fatal(err)
	}
	resp := map[string]any{"clientDataJSON": b64u(cd), "authenticatorData": b64u(ad.Bytes()), "signature": b64u(sig)}
	if withHandle {
		resp["userHandle"] = b64u(a.userHandle)
	}
	out, _ := json.Marshal(map[string]any{
		"id": b64u(a.credID), "rawId": b64u(a.credID), "type": "public-key", "response": resp,
	})
	return out
}

func optsOf(d map[string]any) map[string]any {
	o, _ := d["options"].(map[string]any)
	return o
}

func hasKey(s string, subs ...string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}
