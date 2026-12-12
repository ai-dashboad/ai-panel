package service

import (
	"strings"
	"testing"
	"time"
)

// RFC 6238 appendix B (SHA-1, secret "12345678901234567890"); the RFC lists 8 digits, we use the
// last 6 of the same truncated value.
func TestTOTPRFC6238Vectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	for _, v := range []struct {
		unix int64
		want string
	}{
		{59, "287082"}, {1111111109, "081804"}, {1111111111, "050471"}, {1234567890, "005924"},
		{2000000000, "279037"}, {20000000000, "353130"},
	} {
		if got := totpAt(secret, v.unix/30); got != v.want {
			t.Errorf("T=%d: got %s want %s", v.unix, got, v.want)
		}
	}
}

func TestTOTPSkewAndReplay(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(1111111109, 0)
	cur := now.Unix() / 30
	for _, c := range []struct {
		off int64
		ok  bool
	}{{-2, false}, {-1, true}, {0, true}, {1, true}, {2, false}} {
		step, ok := totpMatch(secret, totpAt(secret, cur+c.off), now, 0)
		if ok != c.ok || (ok && step != cur+c.off) {
			t.Errorf("offset %d: ok=%v step=%d", c.off, ok, step)
		}
	}
	code := totpAt(secret, cur)
	if _, ok := totpMatch(secret, code, now, cur); ok {
		t.Error("a code of an already used step must be refused")
	}
	if _, ok := totpMatch(secret, code, now, cur-1); !ok {
		t.Error("a newer step than the last used must pass")
	}
	for _, bad := range []string{"", "12345", "1234567", "abcdef", "      "} {
		if _, ok := totpMatch(secret, bad, now, 0); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, ok := totpMatch(secret, code[:3]+" "+code[3:], now, 0); !ok {
		t.Error("a code typed as '123 456' must pass")
	}
}

func TestRecoveryCodes(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		c, err := newRecoveryCode()
		if err != nil || !recoveryRe.MatchString(c) || seen[c] {
			t.Fatalf("code %q err=%v", c, err)
		}
		seen[c] = true
		if hashRecoveryCode(strings.ToLower(c)) != hashRecoveryCode(strings.ReplaceAll(c, "-", " ")) {
			t.Fatal("normalisation must ignore case, dashes and spaces")
		}
	}
	if hashRecoveryCode("AAAA-AAAA-AAAA-AAAA") == hashRecoveryCode("AAAA-AAAA-AAAA-AAAB") {
		t.Fatal("hash collision")
	}
}

func TestOtpauthURL(t *testing.T) {
	u := otpauthURL("a b@x", "JBSWY3DPEHPK3PXP")
	if !strings.HasPrefix(u, "otpauth://totp/AI%20Panel:a%20b@x?") || !strings.Contains(u, "secret=JBSWY3DPEHPK3PXP") {
		t.Fatal(u)
	}
}
