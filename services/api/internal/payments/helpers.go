package payments

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

// CanFulfillStatus is true when MarkPaid may create a new grant.
// Already-paid statuses are handled as idempotent no-ops, not new grants.
func CanFulfillStatus(status string) bool {
	switch status {
	case "paid", "fulfillment_pending", "fulfilled", "refunded", "disputed":
		return false
	default:
		return true
	}
}

// IsTerminalMoneyStatus is a refund/dispute that must never be fulfilled again.
func IsTerminalMoneyStatus(status string) bool {
	return status == "refunded" || status == "disputed"
}

// NewHandoffToken is a 32-byte secret bound to an intent/entitlement reveal.
func NewHandoffToken() (raw string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err = io.ReadFull(rand.Reader, b); err != nil {
		return "", nil, err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	return raw, sum[:], nil
}

// HandoffHash hashes a presented reveal token.
func HandoffHash(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// HandoffOK is a constant-time compare of token vs stored hash.
func HandoffOK(raw string, hash []byte) bool {
	if raw == "" || len(hash) == 0 {
		return false
	}
	sum := sha256.Sum256([]byte(raw))
	return hmac.Equal(sum[:], hash)
}

// AllowedHotspotLogin is the NAS login form target (never an arbitrary origin).
func AllowedHotspotLogin(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	host := u.Hostname()
	if host == "login.hotspot" || host == "hotspot.local" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.To4() == nil {
		return false
	}
	return ip.IsPrivate() || ip.IsLoopback()
}

// AcceptPaidAmount is the money invariant: provider must report a positive
// kobo amount that is at least the frozen intent snapshot. Overpay is allowed;
// zero/missing/underpay is not (ADR 0005; Paystack "verify amount").
func AcceptPaidAmount(providerKobo, intentKobo int64) error {
	if providerKobo <= 0 || intentKobo <= 0 {
		return fmt.Errorf("%w: amount missing or zero", ErrInvalidInput)
	}
	if providerKobo < intentKobo {
		return fmt.Errorf("%w: amount mismatch", ErrInvalidInput)
	}
	return nil
}

// ValidNGPhone11 is a local Nigerian mobile: 11 digits starting with 0.
func ValidNGPhone11(raw string) bool {
	n := NormalizeNGPhone(raw)
	if len(n) != 11 || n[0] != '0' {
		return false
	}
	for _, r := range n {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// NormalizeNGPhone accepts 0803…, 234803…, or 803… and returns 0XXXXXXXXXX or "".
func NormalizeNGPhone(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if unicode.IsDigit(r) {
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
		return strings.TrimSpace(raw)
	}
}

// CustomerEmail prefers an explicit address, else pay+{digits}@wifi.syntropy.ng.
func CustomerEmail(email, phone string) string {
	e := strings.TrimSpace(strings.ToLower(email))
	if strings.Contains(e, "@") {
		return e
	}
	var b strings.Builder
	for _, r := range phone {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	d := b.String()
	if d == "" {
		return ""
	}
	return "pay+" + d + "@wifi.syntropy.ng"
}

// IntentReturnURL is the hosted-checkout redirect target (real portal route).
func (s *Service) revealVoucher(ctx context.Context, orgID, voucherID uuid.UUID, decrypt bool) (hint, code string) {
	if s.vouchers == nil {
		return "", ""
	}
	h, c, err := s.vouchers.RevealUnusedCode(ctx, orgID, voucherID)
	if err != nil {
		return "", ""
	}
	if !decrypt {
		return h, ""
	}
	return h, c
}

func IntentReturnURL(portal, slug string, intentID uuid.UUID, mac, ip, linkLogin string) string {
	base := strings.TrimRight(portal, "/")
	if base == "" {
		base = "https://syntropy.com.ng"
	}
	u, err := url.Parse(base + "/p/" + slug + "/intent/" + intentID.String())
	if err != nil {
		return base + "/p/" + slug + "/intent/" + intentID.String()
	}
	q := u.Query()
	if mac != "" {
		q.Set("mac", mac)
	}
	if ip != "" {
		q.Set("ip", ip)
	}
	if linkLogin != "" {
		q.Set("link-login", linkLogin)
	}
	u.RawQuery = q.Encode()
	return u.String()
}
