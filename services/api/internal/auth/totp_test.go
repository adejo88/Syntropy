package auth

import (
	"strings"
	"testing"
	"time"
)

// RFC 6238 appendix B, SHA-1 seed, truncated to 6 digits.
func TestTOTPVectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"} {
		if got := TOTPCode(secret, unix/30); got != want {
			t.Fatalf("t=%d got %s want %s", unix, got, want)
		}
	}
	now := time.Unix(1234567890, 0)
	if VerifyTOTP(secret, "005924", now) != 1234567890/30 {
		t.Fatal("current step")
	}
	if VerifyTOTP(secret, TOTPCode(secret, now.Unix()/30-1), now) < 0 {
		t.Fatal("one step of skew must pass")
	}
	if VerifyTOTP(secret, TOTPCode(secret, now.Unix()/30-3), now) >= 0 || VerifyTOTP(secret, "12345", now) >= 0 {
		t.Fatal("old or short code must fail")
	}
	if u := TOTPURI("Syntropy Console", "a@b.test", secret); !strings.HasPrefix(u, "otpauth://totp/") || !strings.Contains(u, "secret="+TOTPSecretString(secret)) {
		t.Fatal(u)
	}
}
