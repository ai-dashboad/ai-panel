package bootstrap

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureSecretsPersists(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvDataDir, dir)
	t.Setenv(EnvJWTSecret, "")
	t.Setenv(EnvSecretKey, "")

	jwt1, err := EnsureSecrets()
	if err != nil {
		t.Fatal(err)
	}
	if len(jwt1) < 32 {
		t.Fatalf("jwt too short: %q", jwt1)
	}
	sec := os.Getenv(EnvSecretKey)
	if len(sec) < 32 {
		t.Fatalf("secret key too short: %q", sec)
	}
	jwtPath := filepath.Join(dir, secretsSubdir, jwtFile)
	if _, err := os.Stat(jwtPath); err != nil {
		t.Fatal(err)
	}

	// Second call with cleared env reloads from disk.
	t.Setenv(EnvJWTSecret, "")
	t.Setenv(EnvSecretKey, "")
	jwt2, err := EnsureSecrets()
	if err != nil {
		t.Fatal(err)
	}
	if jwt2 != jwt1 {
		t.Fatalf("persisted jwt mismatch: %q vs %q", jwt1, jwt2)
	}
	if os.Getenv(EnvSecretKey) != sec {
		t.Fatal("secret key not reloaded")
	}
}

func TestEnsureSecretsRespectsEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvDataDir, dir)
	t.Setenv(EnvJWTSecret, "from-env-jwt-value-long-enough")
	t.Setenv(EnvSecretKey, "from-env-secret-key-long-enough")
	jwt, err := EnsureSecrets()
	if err != nil {
		t.Fatal(err)
	}
	if jwt != "from-env-jwt-value-long-enough" {
		t.Fatalf("got %q", jwt)
	}
	if _, err := os.Stat(filepath.Join(dir, secretsSubdir, jwtFile)); !os.IsNotExist(err) {
		t.Fatalf("should not write file when env set, err=%v", err)
	}
}
