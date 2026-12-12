package service

import (
	"strings"
	"testing"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/keypool"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
	"github.com/ai-dashboad/ai-panel/backend/pkg/secretbox"
)

func rawKeyColumns(e *env) (provider, pool string) {
	e.db.Raw("SELECT api_key FROM t_provider LIMIT 1").Scan(&provider)
	e.db.Raw("SELECT key_cipher FROM t_provider_api_key LIMIT 1").Scan(&pool)
	return
}

func TestUpstreamKeysEncryptedAtRestMigrationAndRoundTrip(t *testing.T) {
	t.Setenv(secretbox.EnvSecretKey, "unit-test-secret-key")
	t.Setenv(secretbox.EnvJWTSecret, "")
	e := newEnv(t)
	e.usePool(keypool.Policy{})
	m := e.keyedUpstream(mockupstream.Config{}, []string{upKey, "sk-pool-plain"}, nil)
	p := e.provider("penc", m.URL, protoChat) // legacy provider.APIKey = upKey, stored plaintext (pre-migration row)
	e.model("m-enc", "penc")
	// a pre-migration pool row: plaintext credential written straight to the column
	row := data.ProviderAPIKey{ProviderID: p.ID, KeyName: "old", KeyPrefix: "sk-p…", KeyCipher: "sk-pool-plain", Enabled: true,
		Weight: 100, Status: "active"}
	if err := data.CreateProviderAPIKey(e.db, &row); err != nil {
		t.Fatal(err)
	}
	if prov, pool := rawKeyColumns(e); prov != upKey || pool != "sk-pool-plain" {
		t.Fatalf("fixture must start in plaintext: %q %q", prov, pool)
	}

	material, _ := secretbox.KeyMaterial()
	n, err := data.MigrateUpstreamKeysAtRest(e.db, material)
	if err != nil || n != 2 {
		t.Fatalf("migrated %d, err %v", n, err)
	}
	prov, pool := rawKeyColumns(e)
	for _, v := range []string{prov, pool} {
		if !strings.HasPrefix(v, secretbox.Prefix) || strings.Contains(v, "sk-") {
			t.Fatalf("column still readable: %q", v)
		}
	}
	// idempotent: a second run touches nothing and does not double-encrypt
	if n, err := data.MigrateUpstreamKeysAtRest(e.db, material); err != nil || n != 0 {
		t.Fatalf("second run converted %d (err %v)", n, err)
	}
	if p2, k2 := rawKeyColumns(e); p2 != prov || k2 != pool {
		t.Fatal("idempotent migration rewrote ciphertexts")
	}

	// the gateway decrypts transparently: the upstream receives the plaintext credential
	if code, body := e.chat("m-enc", "decrypt me", false); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if h := postRequests(m.Server)[0].Header.Get("Authorization"); h != "Bearer sk-pool-plain" {
		t.Fatalf("upstream must see the decrypted pool key, got %q", h)
	}
	// legacy fallback also works when only provider.APIKey is encrypted
	e.db.Where("1 = 1").Delete(&data.ProviderAPIKey{})
	m.Server.Reset()
	if code, body := e.chat("m-enc", "legacy", false); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if h := postRequests(m.Server)[0].Header.Get("Authorization"); h != "Bearer "+upKey {
		t.Fatalf("legacy key not decrypted: %q", h)
	}
}

func TestSealOnWriteAndPlainWithoutKey(t *testing.T) {
	t.Setenv(secretbox.EnvSecretKey, "k1")
	t.Setenv(secretbox.EnvJWTSecret, "")
	c, err := data.SealUpstreamKey("sk-abc")
	if err != nil || !secretbox.IsEncrypted(c) {
		t.Fatalf("%q %v", c, err)
	}
	if again, _ := data.SealUpstreamKey(c); again != c {
		t.Fatal("sealing is idempotent")
	}
	if pt, err := data.OpenUpstreamKey(c); err != nil || pt != "sk-abc" {
		t.Fatal(pt, err)
	}
	t.Setenv(secretbox.EnvSecretKey, "")
	if v, _ := data.SealUpstreamKey("sk-abc"); v != "sk-abc" {
		t.Fatal("without key material the value stays plaintext (startup WARN)")
	}
	if pt, err := data.OpenUpstreamKey("sk-abc"); err != nil || pt != "sk-abc" {
		t.Fatal("plaintext rows stay readable")
	}
	if _, err := data.OpenUpstreamKey(c); err == nil {
		t.Fatal("an encrypted value without a key must fail closed")
	}
}

func TestWrongSecretKeyFailsClosedWithoutLeak(t *testing.T) {
	t.Setenv(secretbox.EnvSecretKey, "key-A")
	t.Setenv(secretbox.EnvJWTSecret, "")
	e := newEnv(t)
	e.usePool(keypool.Policy{})
	m := e.keyedUpstream(mockupstream.Config{}, nil, nil)
	p := e.poolProvider("pwk", m.URL, protoChat)
	e.poolKey(p, "k", "sk-encrypted-under-A", 1, 0, 0, 0)
	e.model("m-wk", "pwk")
	t.Setenv(secretbox.EnvSecretKey, "key-B") // operator lost / rotated the secret
	resp := e.do("/v1/chat/completions", buildReq(protoChat, "m-wk", "", "x", false, false), nil)
	body := readBody(t, resp)
	if resp.StatusCode == 200 || len(postRequests(m.Server)) != 0 {
		t.Fatalf("undecryptable credential must never be sent upstream (status %d)", resp.StatusCode)
	}
	mustNotContain(t, "client body", body, "sk-encrypted-under-A", secretbox.Prefix)
}
