package payments

import (
	"strings"
	"testing"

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

func TestCanFulfillStatus(t *testing.T) {
	if !CanFulfillStatus("awaiting_customer_payment") || !CanFulfillStatus("grace_active") {
		t.Fatal("open statuses should fulfill")
	}
	for _, s := range []string{"paid", "fulfillment_pending", "fulfilled"} {
		if CanFulfillStatus(s) {
			t.Fatalf("%s is already paid — idempotent skip, not a new grant path", s)
		}
	}
	for _, s := range []string{"refunded", "disputed"} {
		if !IsTerminalMoneyStatus(s) {
			t.Fatalf("%s must be terminal", s)
		}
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

func TestAllowedHotspotLogin(t *testing.T) {
	ok := []string{
		"http://10.10.0.1/login",
		"http://192.168.88.1/login",
		"http://login.hotspot/login",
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
	}
	for _, u := range bad {
		if AllowedHotspotLogin(u) {
			t.Fatalf("deny %s", u)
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
	u := IntentReturnURL("https://syntropy.com.ng/", "shop", id, "aa:bb", "10.0.0.2", "http://10.10.0.1/login")
	if !strings.Contains(u, "/p/shop/intent/"+id.String()) {
		t.Fatalf("path: %s", u)
	}
	if !strings.Contains(u, "mac=aa") || !strings.Contains(u, "link-login=") {
		t.Fatalf("query: %s", u)
	}
	if strings.Contains(u, "intent-return") {
		t.Fatal("must not use missing intent-return route")
	}
}
