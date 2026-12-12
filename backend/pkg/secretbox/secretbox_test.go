package secretbox

import (
	"encoding/base64"
	"strings"
	"testing"
)

var box = Box{HKDFInfo: "test/domain-a", ErrPrefix: "t"}

func TestRoundTripAndRandomNonce(t *testing.T) {
	c1, err := box.EncryptWith("material", "sk_live_abc")
	if err != nil || !strings.HasPrefix(c1, Prefix) || strings.Contains(c1, "sk_live_abc") {
		t.Fatalf("bad ciphertext %q %v", c1, err)
	}
	c2, _ := box.EncryptWith("material", "sk_live_abc")
	if c1 == c2 {
		t.Fatal("nonce must be random")
	}
	if pt, err := box.DecryptWith("material", c1); err != nil || pt != "sk_live_abc" {
		t.Fatalf("%q %v", pt, err)
	}
	if _, err := box.DecryptWith("other", c1); err == nil {
		t.Fatal("wrong key must fail")
	}
	if _, err := box.DecryptWith("", c1); err == nil || !strings.HasPrefix(err.Error(), "t: ") {
		t.Fatalf("missing key must fail with the box prefix: %v", err)
	}
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(c1, Prefix))
	raw[len(raw)-1] ^= 1
	if _, err := box.DecryptWith("material", Prefix+base64.StdEncoding.EncodeToString(raw)); err == nil {
		t.Fatal("tampering must be detected")
	}
	if pt, err := box.DecryptWith("material", "plain"); err != nil || pt != "plain" {
		t.Fatal("plaintext passes through")
	}
	if e, _ := box.EncryptWith("material", ""); e != "" {
		t.Fatal("empty stays empty")
	}
}

func TestDomainSeparation(t *testing.T) {
	other := Box{HKDFInfo: "test/domain-b"}
	c, _ := box.EncryptWith("material", "secret")
	if _, err := other.DecryptWith("material", c); err == nil {
		t.Fatal("boxes with different HKDF info must not read each other's data")
	}
}

func TestKeyMaterialPrecedence(t *testing.T) {
	t.Setenv(EnvSecretKey, "")
	t.Setenv(EnvJWTSecret, "")
	if m, _ := KeyMaterial(); m != "" {
		t.Fatal("none configured")
	}
	t.Setenv(EnvJWTSecret, "jwt")
	if m, src := KeyMaterial(); m != "jwt" || src != EnvJWTSecret {
		t.Fatalf("%s %s", m, src)
	}
	t.Setenv(EnvSecretKey, "dedicated")
	if m, src := KeyMaterial(); m != "dedicated" || src != EnvSecretKey {
		t.Fatalf("%s %s", m, src)
	}
}

func TestEncryptWithoutKeyIsNoop(t *testing.T) {
	t.Setenv(EnvSecretKey, "")
	t.Setenv(EnvJWTSecret, "")
	if v, err := box.Encrypt("x"); err != nil || v != "x" {
		t.Fatalf("%q %v", v, err)
	}
	t.Setenv(EnvSecretKey, "k")
	v, _ := box.Encrypt("x")
	if !IsEncrypted(v) {
		t.Fatal("must encrypt when a key exists")
	}
	if pt, err := box.Decrypt(v); err != nil || pt != "x" {
		t.Fatal("round trip via env")
	}
}

func TestDecryptFallsBackToJWTSecret(t *testing.T) {
	t.Setenv(EnvSecretKey, "")
	t.Setenv(EnvJWTSecret, "jwt-material")
	sealed, err := (Box{}).Encrypt("upstream-key")
	if err != nil || !IsEncrypted(sealed) {
		t.Fatalf("encrypt: %v %q", err, sealed)
	}
	// operator later introduces a dedicated key
	t.Setenv(EnvSecretKey, "dedicated-key")
	got, err := (Box{}).Decrypt(sealed)
	if err != nil || got != "upstream-key" {
		t.Fatalf("fallback decrypt = %q, %v", got, err)
	}
	// new secrets are sealed with the dedicated key and are NOT readable with JWT alone
	fresh, _ := (Box{}).Encrypt("new")
	t.Setenv(EnvSecretKey, "")
	if _, err := (Box{}).Decrypt(fresh); err == nil {
		t.Fatal("secret sealed with dedicated key must not decrypt with JWT_SECRET only")
	}
}
