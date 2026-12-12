package auth

import (
	"testing"
	"time"
)

func TestScopedTokensAreNeverSessions(t *testing.T) {
	m := NewManager("unit-secret", 1)
	scoped, _, err := m.IssueScoped(7, "bob", "mfa", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Parse(scoped); err == nil {
		t.Fatal("Parse (session) must reject a scoped token")
	}
	c, err := m.ParseScoped(scoped, "mfa")
	if err != nil || c.UserID != 7 || c.Username != "bob" || c.Role != "" {
		t.Fatalf("ParseScoped: %+v %v", c, err)
	}
	if _, err := m.ParseScoped(scoped, "other"); err == nil {
		t.Fatal("purpose must match")
	}
	if _, err := m.ParseScoped(scoped, ""); err == nil {
		t.Fatal("empty purpose must never match")
	}
	session, _, _ := m.Issue(7, "bob", "admin")
	if _, err := m.ParseScoped(session, "mfa"); err == nil {
		t.Fatal("a session token is not a scoped token")
	}
	if c, err := m.Parse(session); err != nil || c.Role != "admin" {
		t.Fatalf("session tokens keep working: %+v %v", c, err)
	}
	expired, _, _ := m.IssueScoped(7, "bob", "mfa", -time.Minute)
	if _, err := m.ParseScoped(expired, "mfa"); err == nil {
		t.Fatal("expired scoped token accepted")
	}
	other := NewManager("another-secret", 1)
	if _, err := other.ParseScoped(scoped, "mfa"); err == nil {
		t.Fatal("foreign signature accepted")
	}
	if _, _, err := m.IssueScoped(1, "x", "", time.Minute); err == nil {
		t.Fatal("empty purpose must not be issuable")
	}
}
