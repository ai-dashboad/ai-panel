package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
)

// Regression: a client-supplied X-User-ID header must NEVER establish an identity
// (it used to allow unauthenticated admin impersonation).
func TestJWTRequiredIgnoresXUserIDHeader(t *testing.T) {
	m := auth.NewManager("test-secret-test-secret-test-secret", 1)
	h := JWTOptional(m, nil)(JWTRequired(m, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("X-User-ID", "1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("X-User-ID alone must be rejected, got %d", rec.Code)
	}
}

func TestBearerTokenIdentityWinsOverHeader(t *testing.T) {
	m := auth.NewManager("test-secret-test-secret-test-secret", 1)
	tok, _, err := m.Issue(7, "bob", "user")
	if err != nil {
		t.Fatal(err)
	}
	var got int64
	h := JWTOptional(m, nil)(JWTRequired(m, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = UserID(r.Context())
		w.WriteHeader(http.StatusOK)
	})))

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("X-User-ID", "1") // attacker-controlled; must be ignored
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || got != 7 {
		t.Fatalf("want 200 as user 7, got %d as user %d", rec.Code, got)
	}
}
