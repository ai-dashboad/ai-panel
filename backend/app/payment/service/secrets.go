package service

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/secretbox"
	"gorm.io/gorm"
)

// Secrets at rest.
//
// Secret provider fields (FieldSpec.Secret) are stored as "enc:v1:" + base64(nonce || AES-256-GCM ciphertext)
// inside the PaymentSetting JSON document. The 32-byte key is derived with HKDF-SHA256 from env
// AI_PANEL_SECRET_KEY (preferred) or JWT_SECRET. When neither is set values stay plaintext (startup WARN).
// The primitive lives in pkg/secretbox (shared with the upstream-key encryption); the HKDF info string
// below is unchanged, so ciphertexts written by earlier releases still decrypt.
const (
	secretPrefix  = secretbox.Prefix
	envSecretKey  = secretbox.EnvSecretKey
	envJWTSecret  = secretbox.EnvJWTSecret
	secretHKDFInf = "ai-panel/payment-settings/aes-256-gcm/v1"
)

var paymentBox = secretbox.Box{HKDFInfo: secretHKDFInf, ErrPrefix: "payment"}

var errSecretKeyMissing = paymentBox.ErrKeyMissing()

// secretKeyMaterial returns the raw key material and its env source ("" when none is configured).
func secretKeyMaterial() (material, source string) { return secretbox.KeyMaterial() }

func isEncryptedSecret(v string) bool { return secretbox.IsEncrypted(v) }

// encryptSecretWith always encrypts plain (even if it looks like ciphertext). Empty stays empty.
func encryptSecretWith(material, plain string) (string, error) {
	return paymentBox.EncryptWith(material, plain)
}

// decryptSecretWith decrypts a value written by encryptSecretWith. Values without the prefix are returned as is.
func decryptSecretWith(material, stored string) (string, error) {
	return paymentBox.DecryptWith(material, stored)
}

// encryptSecret encrypts with the process key; without any key it returns plaintext unchanged.
func encryptSecret(plain string) (string, error) { return paymentBox.Encrypt(plain) }

func decryptSecret(stored string) (string, error) { return paymentBox.Decrypt(stored) }

// secretFieldKeys lists the secret field keys of a provider.
func secretFieldKeys(code string) map[string]bool {
	out := map[string]bool{}
	if spec, ok := specFor(code); ok {
		for _, f := range spec.Fields {
			if f.Secret {
				out[f.Key] = true
			}
		}
	}
	return out
}

// encryptProviderFields returns a copy of fields with all secret values encrypted (no-op without a key).
func encryptProviderFields(code string, fields map[string]string) (map[string]string, error) {
	secrets := secretFieldKeys(code)
	out := make(map[string]string, len(fields))
	for k, v := range fields {
		if secrets[k] && v != "" {
			enc, err := encryptSecret(v)
			if err != nil {
				return nil, err
			}
			v = enc
		}
		out[k] = v
	}
	return out, nil
}

// decryptProviderFields returns a copy of fields with secret values decrypted. A value that cannot be
// decrypted is dropped (the provider then reads as unconfigured: fail closed) and logged.
func decryptProviderFields(code string, fields map[string]string) map[string]string {
	secrets := secretFieldKeys(code)
	out := make(map[string]string, len(fields))
	for k, v := range fields {
		if secrets[k] && isEncryptedSecret(v) {
			plain, err := decryptSecret(v)
			if err != nil {
				log.Printf("payment: provider=%s field=%s: %v", code, k, err)
				plain = ""
			}
			v = plain
		}
		out[k] = v
	}
	return out
}

// InitSecrets logs the at-rest encryption status and migrates plaintext secret rows (idempotent).
func InitSecrets(db *gorm.DB) {
	material, source := secretKeyMaterial()
	if material == "" {
		log.Printf("WARN payment: neither %s nor %s is set; payment provider secrets are stored in PLAINTEXT in t_payment_setting", envSecretKey, envJWTSecret)
		return
	}
	n, err := migrateSecretsAtRest(db, material)
	if err != nil {
		log.Printf("WARN payment: secret migration failed: %v", err)
		return
	}
	if n > 0 {
		log.Printf("payment: encrypted %d plaintext secret value(s) at rest (key source: %s)", n, source)
	}
}

// migrateSecretsAtRest encrypts every plaintext secret field in provider rows. Already-encrypted values are
// left untouched, so running it repeatedly is safe. Returns the number of values encrypted.
func migrateSecretsAtRest(db *gorm.DB, material string) (int, error) {
	total := 0
	for _, code := range ProviderCodes {
		var row data.PaymentSetting
		if err := db.Where("setting_key = ?", code).Limit(1).Find(&row).Error; err != nil {
			return total, err
		}
		if row.ID == 0 {
			continue
		}
		var ps ProviderSettings
		if err := json.Unmarshal([]byte(row.Value), &ps); err != nil {
			continue
		}
		secrets := secretFieldKeys(code)
		changed := 0
		for k, v := range ps.Fields {
			if !secrets[k] || v == "" || isEncryptedSecret(v) {
				continue
			}
			enc, err := encryptSecretWith(material, v)
			if err != nil {
				return total, fmt.Errorf("%s.%s: %w", code, k, err)
			}
			ps.Fields[k] = enc
			changed++
		}
		if changed == 0 {
			continue
		}
		b, err := json.Marshal(ps)
		if err != nil {
			return total, err
		}
		if err := db.Model(&data.PaymentSetting{}).Where("id = ?", row.ID).
			Updates(map[string]interface{}{"value": string(b), "updated_at": time.Now()}).Error; err != nil {
			return total, err
		}
		total += changed
	}
	return total, nil
}
