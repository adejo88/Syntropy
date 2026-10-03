package agents

import (
	"testing"

	"github.com/google/uuid"
)

func TestPickVoucherResume(t *testing.T) {
	a := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	b := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	grants := []VoucherGrant{
		{ID: a, MAC: "aa:bb:cc:dd:ee:ff", Valid: true},
		{ID: b, MAC: "11:22:33:44:55:66", Valid: true},
	}
	if id, ok := PickVoucherResume(grants, "AA-BB-CC-DD-EE-FF"); !ok || id != a {
		t.Fatalf("same mac: %s %v", id, ok)
	}
	if _, ok := PickVoucherResume(grants, "00:11:22:33:44:55"); ok {
		t.Fatal("new mac must take a new slot")
	}
	if _, ok := PickVoucherResume(grants, ""); ok {
		t.Fatal("two grants and no mac must not guess")
	}
	one := []VoucherGrant{{ID: a, MAC: "aa:bb:cc:dd:ee:ff", Valid: true}}
	if id, ok := PickVoucherResume(one, ""); !ok || id != a {
		t.Fatalf("single grant no mac: %s %v", id, ok)
	}
	if _, ok := PickVoucherResume(nil, "aa:bb:cc:dd:ee:ff"); ok {
		t.Fatal("exhausted code has nothing to resume")
	}
	pending := []VoucherGrant{{ID: b, MAC: "aa:bb:cc:dd:ee:ff", Pending: true}}
	if id, ok := PickVoucherResume(pending, "aa:bb:cc:dd:ee:ff"); !ok || id != b {
		t.Fatalf("pending same mac: %s %v", id, ok)
	}
}

// AAA-03: resumeRedeemed used to re-bind whatever MAC presented a spent ticket.
func TestMACBindingAllowsResume(t *testing.T) {
	if !MACBindingAllowsResume("AA:BB:CC:DD:EE:FF", "aa-bb-cc-dd-ee-ff") {
		t.Fatal("same device must resume")
	}
	if MACBindingAllowsResume("AA:BB:CC:DD:EE:FF", "00:11:22:33:44:55") {
		t.Fatal("a different device must not take over a bound session")
	}
	if !MACBindingAllowsResume("", "00:11:22:33:44:55") {
		t.Fatal("an unbound session is claimed by the first device")
	}
	if !MACBindingAllowsResume("AA:BB:CC:DD:EE:FF", "") {
		t.Fatal("no MAC learns nothing, so it neither claims nor loses the binding")
	}
	if !MACBindingAllowsResume("not-a-mac", "also-not-a-mac") {
		t.Fatal("garbage on both sides is no binding")
	}
}
