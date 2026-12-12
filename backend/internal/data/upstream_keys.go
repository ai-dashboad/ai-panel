package data

import (
	"log"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/pkg/secretbox"
	"gorm.io/gorm"
)

// upstreamBox encrypts upstream vendor credentials (t_provider.api_key, t_provider_api_key.key_cipher).
// Its HKDF info differs from the payment box, so the derived keys are domain-separated.
var upstreamBox = secretbox.Box{HKDFInfo: "ai-panel/upstream-keys/aes-256-gcm/v1", ErrPrefix: "upstream-key"}

// SealUpstreamKey encrypts a credential for storage ("enc:v1:..."). Without AI_PANEL_SECRET_KEY /
// JWT_SECRET it returns plain unchanged (a startup WARN reports that mode). Already-encrypted
// input is returned as is, so it is safe to call on any value.
func SealUpstreamKey(plain string) (string, error) {
	if plain == "" || secretbox.IsEncrypted(plain) {
		return plain, nil
	}
	return upstreamBox.Encrypt(plain)
}

// OpenUpstreamKey returns the usable credential for a stored value (plaintext passes through).
func OpenUpstreamKey(stored string) (string, error) { return upstreamBox.Decrypt(stored) }

// MaskUpstreamKey renders a display prefix that never reveals the secret ("sk-a…wxyz" for long keys).
func MaskUpstreamKey(plain string) string {
	plain = strings.TrimSpace(plain)
	switch n := len(plain); {
	case n == 0:
		return ""
	case n < 16:
		return "****"
	default:
		return plain[:4] + "…" + plain[n-4:]
	}
}

// InitUpstreamSecrets logs the at-rest encryption status and encrypts plaintext upstream
// credentials in place. It is idempotent: already-encrypted values are left untouched.
func InitUpstreamSecrets(db *gorm.DB) {
	material, source := secretbox.KeyMaterial()
	if material == "" {
		log.Printf("WARN upstream keys: neither %s nor %s is set; provider API keys are stored in PLAINTEXT", secretbox.EnvSecretKey, secretbox.EnvJWTSecret)
		return
	}
	n, err := MigrateUpstreamKeysAtRest(db, material)
	if err != nil {
		log.Printf("WARN upstream keys: encryption migration failed: %v", err)
		return
	}
	if n > 0 {
		log.Printf("upstream keys: encrypted %d plaintext credential(s) at rest (key source: %s)", n, source)
	}
}

// MigrateUpstreamKeysAtRest encrypts every plaintext credential and returns how many were converted.
func MigrateUpstreamKeysAtRest(db *gorm.DB, material string) (int, error) {
	total := 0
	var provs []Provider
	if err := db.Where("api_key <> ''").Find(&provs).Error; err != nil {
		return total, err
	}
	for _, p := range provs {
		if secretbox.IsEncrypted(p.APIKey) {
			continue
		}
		enc, err := upstreamBox.EncryptWith(material, p.APIKey)
		if err != nil {
			return total, err
		}
		if err := db.Model(&Provider{}).Where("id = ?", p.ID).UpdateColumn("api_key", enc).Error; err != nil {
			return total, err
		}
		total++
	}
	var keys []ProviderAPIKey
	if err := db.Where("key_cipher <> ''").Find(&keys).Error; err != nil {
		return total, err
	}
	for _, k := range keys {
		if secretbox.IsEncrypted(k.KeyCipher) {
			continue
		}
		enc, err := upstreamBox.EncryptWith(material, k.KeyCipher)
		if err != nil {
			return total, err
		}
		if err := db.Model(&ProviderAPIKey{}).Where("id = ?", k.ID).UpdateColumn("key_cipher", enc).Error; err != nil {
			return total, err
		}
		total++
	}
	return total, nil
}

// CreateProviderAPIKey inserts a pool key honouring explicit zero values. GORM replaces zero
// values of columns that carry a `default:` tag (weight 100, rate limit 60, enabled true) with
// the default on insert, which would silently turn "0 = unlimited" / "disabled" into something else.
func CreateProviderAPIKey(db *gorm.DB, k *ProviderAPIKey) error {
	weight, rpm, enabled := k.Weight, k.RateLimitPerMinute, k.Enabled
	if err := db.Create(k).Error; err != nil {
		return err
	}
	fix := map[string]interface{}{}
	if weight == 0 {
		fix["weight"] = 0
	}
	if rpm == 0 {
		fix["rate_limit_per_minute"] = 0
	}
	if !enabled {
		fix["enabled"] = false
	}
	if len(fix) > 0 {
		if err := db.Model(&ProviderAPIKey{}).Where("id = ?", k.ID).UpdateColumns(fix).Error; err != nil {
			return err
		}
	}
	k.Weight, k.RateLimitPerMinute, k.Enabled = weight, rpm, enabled
	return nil
}
