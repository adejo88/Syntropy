package payments

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestValidNGPhone11(t *testing.T) {
	if !ValidNGPhone11("08031234567") {
		t.Fatal("11 digit")
	}
	if !ValidNGPhone11("0803 123 4567") {
		t.Fatal("spaces")
	}
	if ValidNGPhone11("0803") || ValidNGPhone11("adejo@mail.com") {
		t.Fatal("invalid")
	}
}

func TestNormalizeNGPhone(t *testing.T) {
	if got := NormalizeNGPhone("0803 000 0000"); got != "08030000000" {
		t.Fatalf("got %s", got)
	}
	if got := NormalizeNGPhone("+2348030000000"); got != "08030000000" {
		t.Fatalf("got %s", got)
	}
	if got := NormalizeNGPhone("8030000000"); got != "08030000000" {
		t.Fatalf("got %s", got)
	}
}

func TestCustomerEmail(t *testing.T) {
	if got := CustomerEmail("Ada@Mail.com", ""); got != "ada@mail.com" {
		t.Fatalf("got %s", got)
	}
	if got := CustomerEmail("", "08030000000"); !strings.HasPrefix(got, "pay+08030000000@") {
		t.Fatalf("got %s", got)
	}
	if CustomerEmail("", "") != "" {
		t.Fatal("empty")
	}
}

func TestCheckoutDescription(t *testing.T) {
	if got := CheckoutDescription("Daily"); got != "WiFi access — Daily" {
		t.Fatalf("got %q", got)
	}
	if got := CheckoutDescription("  "); got != "WiFi access" {
		t.Fatalf("empty name: %q", got)
	}
	if got := CheckoutDescription("Daily\nPlan"); got != "WiFi access — Daily Plan" {
		t.Fatalf("whitespace: %q", got)
	}
}

func TestCanFulfillStatus(t *testing.T) {
	if !CanFulfillStatus("awaiting_customer_payment") || !CanFulfillStatus("grace_active") {
		t.Fatal("open statuses should fulfill")
	}
	for _, s := range []string{"paid", "fulfillment_pending", "fulfilled"} {
		if CanFulfillStatus(s) {
			t.Fatalf("%s is already paid — idempotent skip, not a new grant path", s)
		}
	}
	if !SessionGrantNeeded("grace_active", "session", 0) {
		t.Fatal("grace must still accept the later payment")
	}
	if !SessionGrantNeeded("fulfilled", "session", 0) {
		t.Fatal("fulfilled with no payment grant must still grant access")
	}
	if SessionGrantNeeded("fulfilled", "session", 1) {
		t.Fatal("an existing payment grant must not be duplicated")
	}
	if SessionGrantNeeded("fulfilled", "voucher", 0) || SessionGrantNeeded("paid", "session", 0) {
		t.Fatal("voucher fulfillment and an in-progress payment must not open a second session grant")
	}
	for _, s := range []string{"refunded", "disputed"} {
		if !IsTerminalMoneyStatus(s) {
			t.Fatalf("%s must be terminal", s)
		}
	}
}

func TestRefundCutsAccessOnlyWhenCapturedAmountIsCovered(t *testing.T) {
	if RefundCutsAccess(3000, 10000) || RefundCutsAccess(0, 10000) || RefundCutsAccess(10000, 0) {
		t.Fatal("a partial refund or an unknown capture must leave access in place")
	}
	if !RefundCutsAccess(10000, 10000) || !RefundCutsAccess(12000, 10000) {
		t.Fatal("a refund that covers the captured amount must remove access")
	}
}

func TestHandoffTokenRoundTrip(t *testing.T) {
	raw, hash, err := NewHandoffToken()
	if err != nil || raw == "" || len(hash) != 32 {
		t.Fatalf("token: %v", err)
	}
	if !HandoffOK(raw, hash) {
		t.Fatal("match")
	}
	if HandoffOK(raw+"x", hash) || HandoffOK("", hash) || HandoffOK(raw, nil) {
		t.Fatal("mismatch must fail")
	}
}

func TestSafeDestinationDecodesLinkOrigEsc(t *testing.T) {
	if optionalMAC("aa-bb-cc-dd-ee-ff") != "AA:BB:CC:DD:EE:FF" {
		t.Fatal("intent MAC must persist in canonical form")
	}
	if optionalMAC("not-a-mac") != nil {
		t.Fatal("invalid MAC must be SQL NULL")
	}
	if optionalInet("10.10.0.50") != "10.10.0.50" {
		t.Fatal("client IP must persist")
	}
	if optionalInet("not-an-ip") != nil {
		t.Fatal("invalid IP must be SQL NULL")
	}

	got := safeDestination("http%3A%2F%2Fcaptive.apple.com%2Fhotspot-detect.html")
	if got != "http://captive.apple.com/hotspot-detect.html" {
		t.Fatalf("got %q", got)
	}
	if safeDestination("javascript:alert(1)") != "" {
		t.Fatal("scheme")
	}
}

func TestAllowedHotspotLogin(t *testing.T) {
	ok := []string{
		"http://10.10.0.1/login",
		"http://192.168.88.1/login",
		"http://login.hotspot/login",
		"http://hotspot.local/login",
		"http://172.16.0.1/login?dst=1",
	}
	for _, u := range ok {
		if !AllowedHotspotLogin(u) {
			t.Fatalf("allow %s", u)
		}
	}
	bad := []string{
		"https://evil.example/login",
		"http://169.254.1.1/login",
		"javascript:alert(1)",
		"//evil.test/login",
		"",
		"http://shop.wifi/login",
		"http://evil.wifi/login",
	}
	for _, u := range bad {
		if AllowedHotspotLogin(u) {
			t.Fatalf("deny %s", u)
		}
	}
}

func TestAllowedHotspotLoginExtraHosts(t *testing.T) {
	// Bootstrap default dns-name is {slug}.wifi — first-party, not a wildcard TLD.
	if !AllowedHotspotLogin("http://shop.wifi/login", "shop.wifi") {
		t.Fatal("allow router dns-name")
	}
	if !AllowedHotspotLogin("http://SHOP.WIFI/login", "shop.wifi") {
		t.Fatal("dns-name match is case-insensitive")
	}
	if !AllowedHotspotLogin("http://shop.wifi:80/login", "shop.wifi") {
		t.Fatal("allow dns-name with explicit port")
	}
	if AllowedHotspotLogin("http://evil.wifi/login", "shop.wifi") {
		t.Fatal(".wifi is a public gTLD — do not allow sibling names")
	}
	if AllowedHotspotLogin("https://evil.example/login", "shop.wifi") {
		t.Fatal("extra host must not open the allowlist")
	}
	if !AllowedHotspotLogin("http://shop.wifi/login", "http://shop.wifi/login") {
		t.Fatal("extra host may be a full login URL")
	}
}

func TestRouterHotspotLoginHosts(t *testing.T) {
	base := "http://10.10.0.1/login"
	got := RouterHotspotLoginHosts("shop.wifi", &base)
	want := map[string]bool{"shop.wifi": false, "10.10.0.1": false}
	for _, h := range got {
		if _, ok := want[h]; !ok {
			t.Fatalf("unexpected host %q in %v", h, got)
		}
		want[h] = true
	}
	if !want["shop.wifi"] {
		t.Fatalf("missing dns-name in %v", got)
	}
	if RouterHotspotLoginHosts("login.hotspot", nil) != nil && len(RouterHotspotLoginHosts("login.hotspot", nil)) != 0 {
		// static names are already built-in; helper should not duplicate them
		hosts := RouterHotspotLoginHosts("login.hotspot", nil)
		for _, h := range hosts {
			if h == "login.hotspot" || h == "hotspot.local" {
				t.Fatalf("static host should not be returned as extra: %v", hosts)
			}
		}
	}
}

func TestAcceptPaidAmount(t *testing.T) {
	cases := []struct {
		name     string
		provider int64
		intent   int64
		wantErr  bool
	}{
		{name: "exact match", provider: 50000, intent: 50000},
		{name: "overpay allowed", provider: 50100, intent: 50000},
		{name: "zero rejected", provider: 0, intent: 50000, wantErr: true},
		{name: "negative rejected", provider: -1, intent: 50000, wantErr: true},
		{name: "underpay rejected", provider: 49900, intent: 50000, wantErr: true},
		{name: "zero intent rejected", provider: 50000, intent: 0, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := AcceptPaidAmount(tc.provider, tc.intent)
			if tc.wantErr && err == nil {
				t.Fatalf("provider=%d intent=%d: want error", tc.provider, tc.intent)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("provider=%d intent=%d: %v", tc.provider, tc.intent, err)
			}
		})
	}
}

func TestIntentReturnURL(t *testing.T) {
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	u := IntentReturnURL("https://syntropy.com.ng/", "shop", id, "aa:bb", "10.0.0.2", "http://10.10.0.1/login", "", "")
	if !strings.Contains(u, "/p/shop/intent/"+id.String()) {
		t.Fatalf("path: %s", u)
	}
	if !strings.Contains(u, "mac=aa") || !strings.Contains(u, "link-login=") {
		t.Fatalf("query: %s", u)
	}
	if strings.Contains(u, "handoff=") {
		t.Fatalf("empty handoff must be omitted: %s", u)
	}
	if strings.Contains(u, "intent-return") {
		t.Fatal("must not use missing intent-return route")
	}
}

func TestCheckoutPhoneMatches(t *testing.T) {
	if !CheckoutPhoneMatches("08012345678", "+2348012345678") {
		t.Fatal("local and international forms of the checkout phone must match")
	}
	if CheckoutPhoneMatches("08012345678", "08000000000") || CheckoutPhoneMatches("", "08012345678") {
		t.Fatal("a different or empty phone must not match")
	}
}

func TestDecidePaidRecovery(t *testing.T) {
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	ready := PaidRecoveryInput{
		PhoneOK: true, IntentStatus: "fulfilled", Fulfillment: "session",
		EntitlementStatus: "active", ExpiresAt: now.Add(time.Hour), HasUsername: true, Now: now,
	}
	if DecidePaidRecovery(ready) != RecoverySession {
		t.Fatalf("active paid session: got %v", DecidePaidRecovery(ready))
	}
	pending := ready
	pending.EntitlementStatus = "pending_fulfillment"
	pending.HasUsername = false
	if DecidePaidRecovery(pending) != RecoveryPending {
		t.Fatal("radius rows not written yet must stay pending, not denied")
	}
	wrong := ready
	wrong.PhoneOK = false
	if DecidePaidRecovery(wrong) != RecoveryDenied {
		t.Fatal("wrong phone is denied")
	}
	unpaid := ready
	unpaid.IntentStatus = "awaiting_customer_payment"
	if DecidePaidRecovery(unpaid) != RecoveryDenied {
		t.Fatal("unpaid intent is denied")
	}
	expired := ready
	expired.ExpiresAt = now.Add(-time.Minute)
	if DecidePaidRecovery(expired) != RecoveryExpired {
		t.Fatal("past expires_at is expired")
	}
	voucher := ready
	voucher.Fulfillment = "voucher"
	voucher.EntitlementStatus = ""
	if DecidePaidRecovery(voucher) != RecoveryVoucher {
		t.Fatal("paid voucher fulfillment returns the code path")
	}
}

func TestIntentReturnURLCarriesHandoff(t *testing.T) {
	id := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	u := IntentReturnURL("https://syntropy.com.ng", "shop", id, "aa:bb", "", "http://login.hotspot/login", "", "secret+token/=")
	if !strings.Contains(u, "handoff=secret%2Btoken%2F%3D") {
		t.Fatalf("handoff missing from bank return URL: %s", u)
	}
	if !strings.Contains(u, "link-login=") {
		t.Fatalf("link-login still required so the new webview can reach the NAS: %s", u)
	}
}

func TestIntentReturnURLCarriesSafeDst(t *testing.T) {
	id := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	u := IntentReturnURL("https://syntropy.com.ng", "shop", id, "", "", "", "https://example.net/landing", "")
	if !strings.Contains(u, "dst=https%3A%2F%2Fexample.net%2Flanding") {
		t.Fatalf("safe dst missing: %s", u)
	}
	bad := IntentReturnURL("https://syntropy.com.ng", "shop", id, "", "", "", "javascript:alert(1)", "")
	if strings.Contains(bad, "dst=") {
		t.Fatalf("unsafe dst must be dropped: %s", bad)
	}
}
