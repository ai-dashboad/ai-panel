package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"golang.org/x/crypto/bcrypt"
)

func TestRunCLIVersion(t *testing.T) {
	var out, errb bytes.Buffer
	code, handled := runCLI([]string{"version"}, &out, &errb)
	if !handled || code != 0 || !strings.Contains(out.String(), "ai-panel ") {
		t.Fatalf("handled=%v code=%d out=%q", handled, code, out.String())
	}
}

func TestRunCLIUnknownFallsThrough(t *testing.T) {
	if _, handled := runCLI(nil, nil, nil); handled {
		t.Fatal("no args must start the server")
	}
	if _, handled := runCLI([]string{"serve"}, nil, nil); handled {
		t.Fatal("unknown arg must not be handled")
	}
}

func TestResetPasswordEndToEnd(t *testing.T) {
	t.Setenv("DATABASE_DRIVER", "sqlite")
	t.Setenv("DATABASE_DSN", "file:"+t.TempDir()+"/t.db?cache=shared&_fk=1")
	t.Setenv("AI_PANEL_ADMIN_PASSWORD", "initial-pass-1")
	t.Setenv("AI_PANEL_NEW_PASSWORD", "")
	var out, errb bytes.Buffer

	// no admin exists yet -> must fail cleanly
	if code := cmdResetPassword([]string{"-password", "newpass-1234"}, &out, &errb); code == 0 {
		t.Fatal("expected failure when admin user is missing")
	}

	db, err := data.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := data.SeedIfEmpty(db); err != nil {
		t.Fatal(err)
	}
	var u data.User
	if err := db.Where("username = ?", "admin").First(&u).Error; err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte("initial-pass-1")) != nil {
		t.Fatal("AI_PANEL_ADMIN_PASSWORD was not used by the seed")
	}
	var n int64
	db.Model(&data.User{}).Where("username = ?", "employee").Count(&n)
	if n != 0 {
		t.Fatal("hardened install must not seed the public demo employee")
	}

	out.Reset()
	errb.Reset()
	if code := cmdResetPassword([]string{"-password", "newpass-1234"}, &out, &errb); code != 0 {
		t.Fatalf("reset failed: %s", errb.String())
	}
	db.Where("username = ?", "admin").First(&u)
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte("newpass-1234")) != nil {
		t.Fatal("password not updated")
	}

	out.Reset()
	if code := cmdResetPassword(nil, &out, &errb); code != 0 || !strings.Contains(out.String(), "shown once") {
		t.Fatalf("random reset: code=%d out=%q", code, out.String())
	}
	if code := cmdResetPassword([]string{"-password", "short"}, &out, &errb); code == 0 {
		t.Fatal("short password must be rejected")
	}
}
