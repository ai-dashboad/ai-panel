// Package secretbox is the shared "enc:v1:" at-rest encryption primitive:
// AES-256-GCM, 32-byte key derived with HKDF-SHA256 from AI_PANEL_SECRET_KEY
// (preferred) or JWT_SECRET. Stored form: "enc:v1:" + base64(nonce || ciphertext).
//
// Each consumer (payment settings, upstream provider keys, ...) uses its own Box
// so that the HKDF "info" string domain-separates the derived keys.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"strings"
)

const (
	// Prefix marks an encrypted value (also used as GCM additional data).
	Prefix = "enc:v1:"
	// EnvSecretKey is the dedicated key-material variable.
	EnvSecretKey = "AI_PANEL_SECRET_KEY"
	// EnvJWTSecret is the fallback key material.
	EnvJWTSecret = "JWT_SECRET"
)

// KeyMaterial returns the raw key material and its env source ("" when none is configured).
func KeyMaterial() (material, source string) {
	if v := os.Getenv(EnvSecretKey); strings.TrimSpace(v) != "" {
		return v, EnvSecretKey
	}
	if v := os.Getenv(EnvJWTSecret); strings.TrimSpace(v) != "" {
		return v, EnvJWTSecret
	}
	return "", ""
}

// IsEncrypted reports whether v carries the "enc:v1:" prefix.
func IsEncrypted(v string) bool { return strings.HasPrefix(v, Prefix) }

// Box is one encryption domain.
type Box struct {
	// HKDFInfo domain-separates the derived key (e.g. "ai-panel/payment-settings/aes-256-gcm/v1").
	HKDFInfo string
	// ErrPrefix prefixes error messages (e.g. "payment"), keeping legacy messages stable.
	ErrPrefix string
}

// ErrKeyMissing is returned (wrapped with the box prefix) when an encrypted value is found but no key is configured.
var ErrKeyMissing = errors.New("secretbox: encrypted secret found but neither AI_PANEL_SECRET_KEY nor JWT_SECRET is set")

func (b Box) err(msg string) error {
	if b.ErrPrefix == "" {
		return errors.New("secretbox: " + msg)
	}
	return errors.New(b.ErrPrefix + ": " + msg)
}

// ErrKeyMissing returns the "no key configured" error for this box.
func (b Box) ErrKeyMissing() error {
	return b.err("encrypted secret found but neither AI_PANEL_SECRET_KEY nor JWT_SECRET is set")
}

func (b Box) aead(material string) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, []byte(material), nil, b.HKDFInfo, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// EncryptWith always encrypts plain (even if it looks like ciphertext). Empty stays empty.
func (b Box) EncryptWith(material, plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	aead, err := b.aead(material)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := aead.Seal(nonce, nonce, []byte(plain), []byte(Prefix))
	return Prefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptWith decrypts a value written by EncryptWith. Values without the prefix are returned as is.
func (b Box) DecryptWith(material, stored string) (string, error) {
	if !IsEncrypted(stored) {
		return stored, nil
	}
	if material == "" {
		return "", b.ErrKeyMissing()
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, Prefix))
	if err != nil {
		return "", b.err("corrupt encrypted secret")
	}
	aead, err := b.aead(material)
	if err != nil {
		return "", err
	}
	if len(raw) < aead.NonceSize()+aead.Overhead() {
		return "", b.err("corrupt encrypted secret")
	}
	plain, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], []byte(Prefix))
	if err != nil {
		return "", b.err("cannot decrypt secret (wrong AI_PANEL_SECRET_KEY/JWT_SECRET or corrupt data)")
	}
	return string(plain), nil
}

// Encrypt encrypts with the process key; without any key (or for an empty value) it returns plain unchanged.
func (b Box) Encrypt(plain string) (string, error) {
	material, _ := KeyMaterial()
	if material == "" || plain == "" {
		return plain, nil
	}
	return b.EncryptWith(material, plain)
}

// Decrypt decrypts with the process key.
//
// When AI_PANEL_SECRET_KEY is the primary key but the value was sealed earlier with the JWT_SECRET
// fallback (i.e. before a dedicated key was introduced), decryption falls back to JWT_SECRET so that
// adding AI_PANEL_SECRET_KEY later never strands existing secrets.
func (b Box) Decrypt(stored string) (string, error) {
	material, source := KeyMaterial()
	plain, err := b.DecryptWith(material, stored)
	if err == nil || source != EnvSecretKey {
		return plain, err
	}
	if legacy := strings.TrimSpace(os.Getenv(EnvJWTSecret)); legacy != "" {
		if p2, err2 := b.DecryptWith(legacy, stored); err2 == nil {
			return p2, nil
		}
	}
	return plain, err
}
