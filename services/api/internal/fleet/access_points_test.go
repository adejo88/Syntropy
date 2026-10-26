package fleet

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestAccessPointInstallOps(t *testing.T) {
	id := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	other := uuid.MustParse("cccccccc-cccc-cccc-cccc-cccccccccccc")
	ops := AccessPointInstallOps([]AccessPoint{
		{ID: id, MACAddress: "AA:BB:CC:DD:EE:FF", UplinkPort: "ether3", Address: "10.88.0.10"},
		{ID: other, MACAddress: "11:22:33:44:55:66", UplinkPort: "ether3", Address: "10.88.0.11"},
	})
	rsc := opsToRSC(ops)
	for _, want := range []string{
		"name=vlan-syntropy-ap",
		"vlan-id=88",
		"arp=reply-only",
		"name=ap-dhcp",
		"address-pool=static-only",
		"comment=syntropy-vlan-88",
		"tagged=bridge-syntropy-hs,ether3",
		"frame-types=admit-all",
		"comment=syntropy-ap-port",
		"address=10.88.0.10",
		"mac-address=AA:BB:CC:DD:EE:FF",
		"address=10.88.0.11",
		"mac-address=11:22:33:44:55:66",
		"server=ap-dhcp",
	} {
		if !strings.Contains(rsc, want) {
			t.Fatalf("missing %q in %s", want, rsc)
		}
	}
	if strings.Count(rsc, "tagged=bridge-syntropy-hs,ether3") != 1 {
		t.Fatal("shared uplink must be tagged once")
	}
	if strings.Contains(rsc, "type=bypassed") {
		t.Fatal("install must not add a hotspot bypass")
	}
	if strings.Contains(rsc, "syntropy-vlan-100") {
		t.Fatal("per-AP push must not rewrite the guest VLAN")
	}
	if strings.Contains(rsc, "vlan-filtering") {
		t.Fatal("per-AP push must not enable VLAN filtering")
	}
	for _, op := range ops {
		if !allowedMenuKey(op.Menu) {
			t.Fatalf("menu %s is not allow-listed", op.Menu)
		}
	}
}

func TestAccessPointClearOps(t *testing.T) {
	id := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	removed := AccessPoint{ID: id, MACAddress: "AA:BB:CC:DD:EE:FF", UplinkPort: "ether3"}
	rsc := opsToRSC(AccessPointClearOps(removed, []AccessPoint{{UplinkPort: "ether4"}}))
	for _, want := range []string{
		"/ip dhcp-server lease remove [find comment=syntropy-ap-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb]",
		"/ip hotspot ip-binding remove [find comment=syntropy-ap-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb]",
		"/ip hotspot ip-binding remove [find mac-address=AA:BB:CC:DD:EE:FF]",
		"tagged=bridge-syntropy-hs,ether4",
		"frame-types=admit-only-untagged-and-priority-tagged",
		"comment=syntropy-hs-port",
	} {
		if !strings.Contains(rsc, want) {
			t.Fatalf("missing %q in %s", want, rsc)
		}
	}
	if strings.Contains(rsc, "type=bypassed") || strings.Contains(rsc, "tagged=bridge-syntropy-hs,ether3") {
		t.Fatalf("clear rewrote the trunk badly: %s", rsc)
	}

	shared := opsToRSC(AccessPointClearOps(removed, []AccessPoint{{UplinkPort: "ether3"}}))
	if strings.Contains(shared, "admit-only-untagged-and-priority-tagged") {
		t.Fatal("a port still used by another access point must stay a trunk")
	}
	if !strings.Contains(shared, "tagged=bridge-syntropy-hs,ether3") {
		t.Fatal("remaining uplink missing from VLAN 88")
	}
}

func TestClearAccessPointBypassOps(t *testing.T) {
	id := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	rsc := opsToRSC(ClearAccessPointBypassOps(id, "AA:BB:CC:DD:EE:FF"))
	if strings.Contains(rsc, " add ") || strings.Contains(rsc, "type=bypassed") {
		t.Fatalf("clear-bypass must only remove bindings: %s", rsc)
	}
	if !strings.Contains(rsc, "/ip hotspot ip-binding remove [find comment=syntropy-ap-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb]") {
		t.Fatal(rsc)
	}
}

func TestNextAPAddress(t *testing.T) {
	first, err := nextAPAddress(nil)
	if err != nil || first.String() != "10.88.0.10" {
		t.Fatalf("first=%s err=%v", first, err)
	}
	got, err := nextAPAddress([]netip.Addr{
		netip.MustParseAddr("10.88.0.10"),
		netip.MustParseAddr("10.88.0.12"),
	})
	if err != nil || got.String() != "10.88.0.11" {
		t.Fatalf("got=%s err=%v", got, err)
	}
	used := make([]netip.Addr, 0, APLeaseLast-APLeaseFirst+1)
	for host := APLeaseFirst; host <= APLeaseLast; host++ {
		used = append(used, netip.AddrFrom4([4]byte{10, 88, 0, byte(host)}))
	}
	if _, err := nextAPAddress(used); err == nil {
		t.Fatal("full range must conflict")
	}
}

func TestValidateUplinkPort(t *testing.T) {
	if _, err := validateUplinkPort("  ", "ether1"); err == nil {
		t.Fatal("blank")
	}
	if _, err := validateUplinkPort("ether1", "ether1"); err == nil {
		t.Fatal("wan")
	}
	if _, err := validateUplinkPort("ether1", ""); err == nil {
		t.Fatal("default wan")
	}
	for _, bad := range []string{"wifi1", "wlan1", "bridge-syntropy-hs", "vlan-syntropy-ap", "wg-syntropy", "lo", "ether3;drop"} {
		if _, err := validateUplinkPort(bad, "ether1"); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	got, err := validateUplinkPort(" ether3 ", "ether1")
	if err != nil || got != "ether3" {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestUplinkMatchesDesiredPorts(t *testing.T) {
	if err := uplinkMatchesDesiredPorts("ether3", nil); err != nil {
		t.Fatal(err)
	}
	raw := json.RawMessage(`{"bridge":{"ports":["ether2","ether3"]}}`)
	if err := uplinkMatchesDesiredPorts("ether3", raw); err != nil {
		t.Fatal(err)
	}
	if err := uplinkMatchesDesiredPorts("ether5", raw); err == nil {
		t.Fatal("ether5 is not a configured bridge port")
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
