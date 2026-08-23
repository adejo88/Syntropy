package radiuswriter

import (
	"strings"
	"unicode"

	"github.com/google/uuid"
)

// NormalizeVoucherCode keeps A–Z / 0–9 only (uppercase).
func NormalizeVoucherCode(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range strings.ToUpper(strings.TrimSpace(raw)) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// GroupVoucherCode inserts dashes for print. 10-char stays XXXXX-XXXXX.
func GroupVoucherCode(raw string) string {
	code := NormalizeVoucherCode(raw)
	n := len(code)
	switch {
	case n <= 4:
		return code
	case n == 10:
		return code[:5] + "-" + code[5:]
	case n%4 == 0:
		return joinEvery(code, 4)
	case n%3 == 0:
		return joinEvery(code, 3)
	case n%2 == 0:
		mid := n / 2
		return code[:mid] + "-" + code[mid:]
	default:
		return code
	}
}

func joinEvery(code string, size int) string {
	var b strings.Builder
	for i := 0; i < len(code); i += size {
		if i > 0 {
			b.WriteByte('-')
		}
		end := i + size
		if end > len(code) {
			end = len(code)
		}
		b.WriteString(code[i:end])
	}
	return b.String()
}

// NormalizeMAC returns AA:BB:CC:DD:EE:FF or "".
func NormalizeMAC(raw string) string {
	var hex []rune
	for _, r := range strings.ToUpper(raw) {
		if unicode.Is(unicode.Hex_Digit, r) {
			hex = append(hex, r)
		}
	}
	if len(hex) != 12 {
		return ""
	}
	var b strings.Builder
	for i, r := range hex {
		if i > 0 && i%2 == 0 {
			b.WriteByte(':')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// LoginUsername is the RADIUS User-Name written to radcheck (ADR 0006).
// Phone and voucher code are display/restore only — never the AAA key.
func LoginUsername(svcType, phone, voucherCode string, entitlementID uuid.UUID) string {
	_ = phone
	_ = voucherCode
	if entitlementID == uuid.Nil {
		return ""
	}
	if svcType == "pppoe" {
		return "p_" + compactUUID(entitlementID)
	}
	return "e_" + compactUUID(entitlementID)
}

func digitsPhone(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	switch {
	case len(d) == 11 && d[0] == '0':
		return d
	case len(d) == 13 && strings.HasPrefix(d, "234"):
		return "0" + d[3:]
	case len(d) == 10 && d[0] != '0':
		return "0" + d
	default:
		return ""
	}
}

func compactUUID(id uuid.UUID) string {
	return strings.ReplaceAll(id.String(), "-", "")
}
