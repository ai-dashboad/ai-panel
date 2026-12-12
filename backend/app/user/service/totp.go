package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 default (HMAC-SHA1); authenticator apps expect it
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/secretbox"
)

// RFC 6238 TOTP (HMAC-SHA1, 6 digits, 30 s step) implemented with the standard library only.
const (
	totpDigits = 6
	totpPeriod = 30
	totpSkew   = 1 // accept the previous and the next step as well
	totpIssuer = "AI Panel"

	recoveryCodeCount = 10
	recoveryAlphabet  = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // 32 symbols, no 0/O/1/I: unbiased with a random byte
)

// totpBox seals TOTP secrets at rest (domain-separated HKDF key).
var totpBox = secretbox.Box{HKDFInfo: "ai-panel/user-totp/aes-256-gcm/v1", ErrPrefix: "totp"}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func newTOTPSecret() (raw []byte, text string, err error) {
	raw = make([]byte, 20) // 160 bit, the RFC 4226 recommendation
	if _, err = rand.Read(raw); err != nil {
		return nil, "", err
	}
	return raw, b32.EncodeToString(raw), nil
}

// totpAt is the code of the 30 s step number `step`.
func totpAt(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := (uint32(sum[off])&0x7f)<<24 | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	mod := uint32(1)
	for i := 0; i < totpDigits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", totpDigits, bin%mod)
}

// totpMatch checks code against steps now-1..now+1 and returns the matching step. Steps <= lastStep
// are refused (a code is single use). All candidates are compared in constant time.
func totpMatch(secret []byte, code string, now time.Time, lastStep int64) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != totpDigits {
		return 0, false
	}
	cur := now.Unix() / totpPeriod
	var hit int64
	found := false
	for d := int64(-totpSkew); d <= totpSkew; d++ {
		st := cur + d
		if subtle.ConstantTimeCompare([]byte(totpAt(secret, st)), []byte(code)) == 1 && st > lastStep && !found {
			hit, found = st, true
		}
	}
	return hit, found
}

// otpauthURL is the provisioning URI shown as QR code by the client.
func otpauthURL(account, secretText string) string {
	label := url.PathEscape(totpIssuer + ":" + account)
	q := url.Values{}
	q.Set("secret", secretText)
	q.Set("issuer", totpIssuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprint(totpDigits))
	q.Set("period", fmt.Sprint(totpPeriod))
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// newRecoveryCode makes "xxxx-xxxx-xxxx-xxxx" (16 symbols from a 32-letter alphabet = 80 bits).
func newRecoveryCode() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	var sb strings.Builder
	for i, v := range b {
		if i > 0 && i%4 == 0 {
			sb.WriteByte('-')
		}
		sb.WriteByte(recoveryAlphabet[int(v)%len(recoveryAlphabet)])
	}
	return sb.String(), nil
}

// normalizeRecoveryCode makes user input comparable: upper case, no dashes or spaces.
func normalizeRecoveryCode(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	return strings.NewReplacer("-", "", " ", "").Replace(s)
}

func hashRecoveryCode(s string) string { return sha256Hex(normalizeRecoveryCode(s)) }
