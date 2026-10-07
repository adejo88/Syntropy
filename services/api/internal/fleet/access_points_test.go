package fleet

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestAccessPointBypassOps(t *testing.T) {
	id := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	ops := AccessPointBypassOps(id, "AA:BB:CC:DD:EE:FF")
	if len(ops) != 3 {
		t.Fatalf("ops=%d", len(ops))
	}
	rsc := opsToRSC(ops)
	for _, want := range []string{
		"/ip hotspot ip-binding remove [find comment=syntropy-ap-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb]",
		"/ip hotspot ip-binding remove [find mac-address=AA:BB:CC:DD:EE:FF]",
		"/ip hotspot ip-binding add comment=syntropy-ap-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb mac-address=AA:BB:CC:DD:EE:FF type=bypassed",
	} {
		if !strings.Contains(rsc, want) {
			t.Fatalf("missing %q in %s", want, rsc)
		}
	}
	for _, op := range ops {
		if !allowedMenuKey(op.Menu) {
			t.Fatalf("menu %s is not allow-listed", op.Menu)
		}
	}
	clear := opsToRSC(AccessPointClearOps(id, "AA:BB:CC:DD:EE:FF"))
	if strings.Contains(clear, " add ") {
		t.Fatalf("clear must not add a binding: %s", clear)
	}
}

func TestValidateAccessPointName(t *testing.T) {
	if _, err := validateAccessPointName("  "); err == nil {
		t.Fatal("blank name")
	}
	if _, err := validateAccessPointName("Huawei hall"); err != nil {
		t.Fatal(err)
	}
}
