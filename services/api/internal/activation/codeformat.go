// Code format for tenant activation codes.
package activation

import (
	"crypto/rand"
	"strings"
	"unicode"
)

const (
	// Prefix keeps activation codes visually distinct from voucher codes
	// (which share the Crockford alphabet but carry no prefix).
	Prefix = "SYA"

	// bodyChars is 32 symbols: A-Z without I/O, digits without 0/1. Five bits
	// per char; a 20-char body carries 100 bits of entropy — well past the
	// 112-bit NIST SP 800-63B §5.1.2.2 look-up-secret bar once combined with
	// the keyed hash at rest (the HMAC pepper is what closes the gap, exactly
	// as vouchers do).
	bodyChars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

	// bodyLen chars grouped 5-5-5-5 after the prefix.
	bodyLen = 20
)

// Generate returns a display code of the form SYA-XXXXX-XXXXX-XXXXX-XXXXX.
// Hash the Normalize form, never the display form.
func Generate() (string, error) {
	buf := make([]byte, bodyLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	// 256 % 32 == 0, so byte % 32 is uniform over this alphabet (no rejection
	// sampling needed — see agents.randomAlphabetIndexes for the general case).
	var sb strings.Builder
	sb.WriteString(Prefix)
	for g := 0; g < 4; g++ {
		sb.WriteByte('-')
		for i := 0; i < 5; i++ {
			sb.WriteByte(bodyChars[buf[g*5+i]%32])
		}
	}
	return sb.String(), nil
}

// Normalize canonicalizes a typed or pasted code: uppercase, separators and
// whitespace dropped. Lookup is by hashing this form.
func Normalize(code string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToUpper(r)
	}, strings.TrimSpace(code))
}

// Hint masks the middle of a display code for listings: SYA-XXXXX…​XXXXX.
func Hint(display string) string {
	compact := Normalize(display)
	n := len(compact)
	if n == 0 {
		return "****"
	}
	if n <= 8 {
		return compact[:2] + "****" + compact[n-2:]
	}
	return compact[:6] + "…" + compact[n-4:]
}
