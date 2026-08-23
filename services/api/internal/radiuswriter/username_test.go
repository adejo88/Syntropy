package radiuswriter

import (
	"testing"

	"github.com/google/uuid"
)

func TestNormalizeVoucherCode(t *testing.T) {
	if got := NormalizeVoucherCode("z629n-5kqum"); got != "Z629N5KQUM" {
		t.Fatalf("got %s", got)
	}
	if got := NormalizeVoucherCode(" z6 29n 5k qum "); got != "Z629N5KQUM" {
		t.Fatalf("spaces: %s", got)
	}
}

func TestGroupVoucherCode(t *testing.T) {
	if got := GroupVoucherCode("Z629N5KQUM"); got != "Z629N-5KQUM" {
		t.Fatalf("got %s", got)
	}
	if got := GroupVoucherCode("ABCDEFGH"); got != "ABCD-EFGH" {
		t.Fatalf("8: %s", got)
	}
	if got := GroupVoucherCode("ABCDEF"); got != "ABC-DEF" {
		t.Fatalf("6: %s", got)
	}
	if got := GroupVoucherCode("ABCDEFGHIJKL"); got != "ABCD-EFGH-IJKL" {
		t.Fatalf("12: %s", got)
	}
	if got := GroupVoucherCode("AB12"); got != "AB12" {
		t.Fatalf("short must stay ungrouped: %s", got)
	}
}

func TestNormalizeMAC(t *testing.T) {
	if got := NormalizeMAC("76-35-f2-b6-7a-96"); got != "76:35:F2:B6:7A:96" {
		t.Fatalf("got %s", got)
	}
	if NormalizeMAC("bad") != "" {
		t.Fatal("invalid")
	}
}

func TestLoginUsername(t *testing.T) {
	id := uuid.MustParse("ea6c38ae-92e3-44a0-b5cb-8987d231469d")
	wantHS := "e_ea6c38ae92e344a0b5cb8987d231469d"
	wantPP := "p_ea6c38ae92e344a0b5cb8987d231469d"
	if got := LoginUsername("hotspot", "08054949596", "", id); got != wantHS {
		t.Fatalf("phone must not be User-Name: %s", got)
	}
	if got := LoginUsername("hotspot", "", "z629n-5kqum", id); got != wantHS {
		t.Fatalf("voucher must not be User-Name: %s", got)
	}
	if got := LoginUsername("pppoe", "08054949596", "", id); got != wantPP {
		t.Fatalf("pppoe: %s", got)
	}
	if got := LoginUsername("hotspot", "", "", id); got != wantHS {
		t.Fatalf("fallback: %s", got)
	}
	if got := LoginUsername("hotspot", "08054949596", "", uuid.Nil); got != "" {
		t.Fatalf("nil entitlement must not invent a shared name: %q", got)
	}
}

func TestLoginUsernameNoCrossEntitlementCollision(t *testing.T) {
	phone := "08011111111"
	a := LoginUsername("hotspot", phone, "", uuid.MustParse("11111111-1111-1111-1111-111111111111"))
	b := LoginUsername("hotspot", phone, "", uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	if a == "" || a == b {
		t.Fatalf("same phone must get distinct usernames: %s %s", a, b)
	}
}
