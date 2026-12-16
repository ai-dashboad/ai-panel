// Package bootstrap persists deploy secrets under the data volume when env is empty,
// so Coolify / bare Docker installs need only a mounted /data directory.
package bootstrap

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const (
	EnvDataDir   = "AI_PANEL_DATA_DIR"
	EnvJWTSecret = "JWT_SECRET"
	EnvSecretKey = "AI_PANEL_SECRET_KEY"

	defaultDataDir = "/data"
	secretsSubdir  = "secrets"
	jwtFile        = "jwt"
	secretKeyFile  = "secret_key"
)

// DataDir returns AI_PANEL_DATA_DIR or /data.
func DataDir() string {
	if d := strings.TrimSpace(os.Getenv(EnvDataDir)); d != "" {
		return d
	}
	return defaultDataDir
}

// EnsureSecrets loads or creates JWT_SECRET and AI_PANEL_SECRET_KEY.
// Prefer existing env; otherwise read/write files under $DATA_DIR/secrets/.
// Returns the JWT secret to use for the session manager.
func EnsureSecrets() (jwtSecret string, err error) {
	dir := filepath.Join(DataDir(), secretsSubdir)
	jwtSecret, err = ensureOne(EnvJWTSecret, filepath.Join(dir, jwtFile), 64)
	if err != nil {
		return "", err
	}
	if _, err = ensureOne(EnvSecretKey, filepath.Join(dir, secretKeyFile), 64); err != nil {
		return jwtSecret, err
	}
	return jwtSecret, nil
}

func ensureOne(envName, path string, nbytes int) (string, error) {
	if v := strings.TrimSpace(os.Getenv(envName)); v != "" {
		return v, nil
	}
	if b, err := os.ReadFile(path); err == nil {
		v := strings.TrimSpace(string(b))
		if v != "" {
			_ = os.Setenv(envName, v)
			log.Printf("bootstrap: loaded %s from %s", envName, path)
			return v, nil
		}
	}
	v, err := randomHex(nbytes)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("bootstrap: mkdir %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(v+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("bootstrap: write %s: %w", path, err)
	}
	_ = os.Setenv(envName, v)
	log.Printf("bootstrap: generated %s and saved to %s (set the env var to pin it)", envName, path)
	return v, nil
}

func randomHex(nbytes int) (string, error) {
	b := make([]byte, nbytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
