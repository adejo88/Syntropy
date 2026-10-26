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
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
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

// SessionGrantNeeded is true when a verified session payment still has no
// payment entitlement. fulfilled is an idempotent skip once that grant
// exists. It is not a skip when grace provisioning marked the intent
// fulfilled before the customer paid: the receipt is real and the paid
// access was never created.
func SessionGrantNeeded(status, fulfillment string, paymentGrants int) bool {
	if fulfillment == "voucher" {
		return false
	}
	if CanFulfillStatus(status) {
		return true
	}
	return status == "fulfilled" && paymentGrants == 0
}

// IsTerminalMoneyStatus is a refund/dispute that must never be fulfilled again.
func IsTerminalMoneyStatus(status string) bool {
	return status == "refunded" || status == "disputed"
}

// RefundCutsAccess is true when recorded refunds cover the captured charge.
// A smaller refund is an adjustment and leaves the paid login in place.
func RefundCutsAccess(refundedKobo, capturedKobo int64) bool {
	return capturedKobo > 0 && refundedKobo >= capturedKobo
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

// CheckoutPhoneMatches is true when both values are the same Nigerian mobile.
func CheckoutPhoneMatches(stored, given string) bool {
	s := NormalizeNGPhone(stored)
	g := NormalizeNGPhone(given)
	if !ValidNGPhone11(s) || !ValidNGPhone11(g) {
		return false
	}
	return hmac.Equal([]byte(s), []byte(g))
}

// RecoveryKind is the phone-recovery outcome for a paid intent.
type RecoveryKind int

const (
	RecoveryDenied RecoveryKind = iota
	RecoveryPending
	RecoverySession
	RecoveryVoucher
	RecoveryExpired
)

// PaidRecoveryInput is the paid-intent state used to decide phone recovery.
type PaidRecoveryInput struct {
	PhoneOK           bool
	IntentStatus      string
	Fulfillment       string
	EntitlementStatus string
	ExpiresAt         time.Time
	HasUsername       bool
	Now               time.Time
}

// DecidePaidRecovery says whether a matching checkout phone may receive access.
// A wrong phone and an unpaid intent are the same denial so callers do not
// learn which one failed. Provision that has not reached RADIUS stays pending.
func DecidePaidRecovery(in PaidRecoveryInput) RecoveryKind {
	if !in.PhoneOK {
		return RecoveryDenied
	}
	switch in.IntentStatus {
	case "paid", "fulfillment_pending", "fulfilled":
	default:
		return RecoveryDenied
	}
	if in.Fulfillment == "voucher" {
		if in.IntentStatus == "fulfillment_pending" {
			return RecoveryPending
		}
		return RecoveryVoucher
	}
	switch in.EntitlementStatus {
	case "", "pending_fulfillment":
		return RecoveryPending
	case "expired", "revoked":
		return RecoveryExpired
	}
	if !in.ExpiresAt.IsZero() && !in.Now.Before(in.ExpiresAt) {
		return RecoveryExpired
	}
	if in.EntitlementStatus == "active" || in.EntitlementStatus == "grace" {
		if in.HasUsername {
			return RecoverySession
		}
		return RecoveryPending
	}
	return RecoveryDenied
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
// extraHosts are first-party names configured on the router (dns-name /
// hotspot_login_base_url). They are not a wildcard: .wifi is a public gTLD.
func AllowedHotspotLogin(raw string, extraHosts ...string) bool {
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
	host := strings.ToLower(u.Hostname())
	if host == "login.hotspot" || host == "hotspot.local" {
		return true
	}
	for _, extra := range extraHosts {
		if h := normalizeLoginHost(extra); h != "" && h == host {
			return true
		}
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.To4() == nil {
		return false
	}
	return ip.IsPrivate() || ip.IsLoopback()
}

// RouterHotspotLoginHosts are admin-configured NAS hostnames for this router.
// Static names (login.hotspot, hotspot.local) are already built into AllowedHotspotLogin.
func RouterHotspotLoginHosts(dnsName string, loginBaseURL *string) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(raw string) {
		h := normalizeLoginHost(raw)
		if h == "" || h == "login.hotspot" || h == "hotspot.local" {
			return
		}
		if _, ok := seen[h]; ok {
			return
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	add(dnsName)
	if loginBaseURL != nil {
		add(*loginBaseURL)
	}
	return out
}

func normalizeLoginHost(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		if strings.ContainsAny(raw, "/:") {
			if u, err := url.Parse("http://" + raw); err == nil && u.Hostname() != "" {
				return strings.ToLower(u.Hostname())
			}
		}
		return strings.TrimSuffix(raw, ".")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	return strings.ToLower(u.Hostname())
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

// CheckoutDescription is the customer-facing PSP narration.
// Example: "WiFi access — Daily". Empty/blank name → "WiFi access".
func CheckoutDescription(packageName string) string {
	name := strings.Join(strings.Fields(packageName), " ")
	if name == "" {
		return "WiFi access"
	}
	return "WiFi access — " + name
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

func IntentReturnURL(portal, slug string, intentID uuid.UUID, mac, ip, linkLogin, dst, handoff string) string {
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
	if d := safeDestination(dst); d != "" {
		q.Set("dst", d)
	}
	// Bank apps return in a fresh webview. The portal cookie does not come
	// with them, so the reveal secret has to ride on this callback URL.
	if tok := strings.TrimSpace(handoff); tok != "" {
		q.Set("handoff", tok)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// safeDestination keeps only http(s) absolute URLs for ?dst= so a crafted
// portal link cannot steer the router's post-login redirect into exotic schemes.
// One round of percent-decoding covers MikroTik $(link-orig-esc) in the query.
func safeDestination(dst string) string {
	dst = strings.TrimSpace(dst)
	if dst == "" {
		return ""
	}
	if parsed := parseHTTPURL(dst); parsed != "" {
		return parsed
	}
	if unesc, err := url.QueryUnescape(dst); err == nil && unesc != dst {
		return parseHTTPURL(unesc)
	}
	return ""
}

func parseHTTPURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return raw
}

func optionalMAC(raw string) any {
	m := radiuswriter.NormalizeMAC(raw)
	if m == "" {
		return nil
	}
	return m
}

func optionalInet(raw string) any {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if ip := net.ParseIP(s); ip == nil {
		return nil
	}
	return s
}
