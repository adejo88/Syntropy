package fleet

import (
	"strings"
	"testing"
)

func TestRenderNetworkConfigRSC(t *testing.T) {
	var req NetworkConfigRequest
	req.Services.Hotspot = true
	req.Services.PPPoE = true
	req.Hotspot.AntiSharing = true
	req.Hotspot.DNSName = "myhotspot.wifi"
	req.Hotspot.GatewayCIDR = "10.10.0.1/24"
	req.Bridge.Ports = []string{"ether2", "ether3", "ether1", "wlan1"} // ether1 filtered as WAN
	req.WANInterface = "ether1"
	req.WiFi.Enabled = true
	req.WiFi.SSID = "HixNet WiFi"
	req.PPPoE.Enabled = true

	rsc, report := RenderNetworkConfigRSC(req, "syn-test")

	for _, want := range []string{
		"bridge-syntropy-hs",
		"interface=ether2",
		"interface=ether3",
		"interface=wlan1",
		"dns-name=myhotspot.wifi",
		"name=hs-pool",
		"name=hs-dhcp",
		"hs-syntropy",
		"syntropy-pppoe",
		"HixNet WiFi",
		"syntropy-tether",
		"syn-test",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("network rsc missing %q", want)
		}
	}
	for _, line := range strings.Split(rsc, "\n") {
		if strings.Contains(line, "interface=ether1") && strings.Contains(line, "syntropy-hs-port") {
			t.Fatal("WAN ether1 must not be added as bridge port")
		}
	}
	if !strings.Contains(rsc, "address-pool=static-only") || !strings.Contains(rsc, "vlan-filtering=yes") {
		t.Fatal("network apply must install static-only AP DHCP and enable VLAN filtering")
	}
	if !strings.Contains(rsc, "security-profiles add name=syntropy-hs-open") {
		t.Fatal("captive SSID must use a dedicated open profile")
	}
	if strings.Contains(rsc, "security-profiles set [find default] mode=none") {
		t.Fatal("must not open the default wireless security profile")
	}
	if len(report) < 5 {
		t.Fatalf("expected >=5 report items, got %d", len(report))
	}
	foundPorts := false
	for _, r := range report {
		if r.Code == "ports" && r.OK {
			foundPorts = true
		}
	}
	if !foundPorts {
		t.Fatal("expected ports report item ok")
	}
}

func TestRenderRSCCompleteSiteKitPorts(t *testing.T) {
	rsc := RenderRSC(BootstrapParams{
		NasIdentifier:  "syn-kit",
		PortalSlug:     "kit",
		Mode:           BootstrapModeFull,
		RadiusHost:     "r.example",
		RadiusSecret:   "s",
		WGEndpoint:     "hub.example:51820",
		WGAllowedIP:    "10.66.0.9/32",
		WGHubPublicKey: "HUB",
		IncludeSecrets: true,
		WGPrivateKey:   "PRIV",
		PortalHost:     "gate.example",
		APIHost:        "api.example",
		WANInterface:   "ether1",
		HotspotDNSName: "shop.wifi",
		BridgePorts:    []string{"ether2", "wlan1", "ether1"},
		WifiEnabled:    true,
		WifiSSID:       "Shop Free",
	})
	if !strings.Contains(rsc, "interface=ether2 pvid=100 frame-types=admit-only-untagged-and-priority-tagged ingress-filtering=yes comment=syntropy-hs-port") {
		t.Fatal("complete kit should attach ether2 to Hotspot bridge")
	}
	if strings.Contains(rsc, "interface=ether1 pvid=100") {
		t.Fatal("must not bridge WAN")
	}
	if !strings.Contains(rsc, `Shop Free`) {
		t.Fatal("wifi ssid missing")
	}
}

func TestNetworkConfigVLANCutoverOrder(t *testing.T) {
	req := NetworkConfigRequest{}
	req.Services.Hotspot = true
	req.Hotspot.GatewayCIDR = "10.10.0.1/24"
	req.Bridge.Ports = []string{"ether2", "ether3"}
	req.WANInterface = "ether1"
	req.AccessPointUplinks = []string{"ether3"}
	ops := NetworkConfigOps(req, "syn-test")
	if len(ops) > 200 {
		t.Fatalf("network apply is %d ops; hub rejects more than 200", len(ops))
	}
	rsc := opsToRSC(ops)
	arm := strings.Index(rsc, "name=syntropy-vlan-rollback")
	move := strings.Index(rsc, "comment=syntropy-hs-gateway interface=vlan-syntropy-hs")
	filter := strings.Index(rsc, "vlan-filtering=yes")
	if arm < 0 || move < 0 || filter < 0 || !(arm < move && move < filter) {
		t.Fatalf("rollback must be armed before the gateway moves and disarmed after filtering: arm=%d move=%d filter=%d", arm, move, filter)
	}
	if strings.Count(rsc, "vlan-filtering=yes") != 1 {
		t.Fatal("filtering is set once, last")
	}
	if !strings.Contains(rsc, "interface=vlan-syntropy-hs list=LAN") || !strings.Contains(rsc, "interface=vlan-syntropy-ap list=LAN") {
		t.Fatal("LAN list must be the VLAN interfaces")
	}
	if strings.Contains(rsc, "type=bypassed") {
		t.Fatal("network apply must not add a hotspot bypass")
	}
	for _, op := range ops {
		if !allowedMenuKey(op.Menu) {
			t.Fatalf("menu %s is not allow-listed", op.Menu)
		}
	}
	// The terminal input drop is the very last op (input_chain.go); the
	// rollback disarm is the last op before it.
	last := ops[len(ops)-1]
	if !isTerminalInputDrop(last) {
		t.Fatalf("terminal input drop must be the last op, got %+v", last)
	}
	disarm := ops[len(ops)-2]
	if disarm.Menu != "/system/scheduler" || disarm.Action != OpActionRemoveWhere {
		t.Fatalf("disarm must be the last op before the terminal drop, got %+v", disarm)
	}
}

func TestNetworkConfigEmptyPortsDoNotStrip(t *testing.T) {
	var req NetworkConfigRequest
	req.Services.Hotspot = true
	req.WiFi.Enabled = true
	req.WiFi.Interface = "wlan1"
	ops, report := networkConfigPlan(req, "syn-test")
	for _, op := range ops {
		if op.Menu == "/interface/bridge/port" {
			t.Fatalf("empty port list must not touch bridge ports: %+v", op)
		}
	}
	var flagged bool
	for _, item := range report {
		if item.Code == "ports" && !item.OK {
			flagged = true
		}
	}
	if !flagged {
		t.Fatal("empty port list must be reported as not ok")
	}
}

func TestNetworkConfigDetachesPortBeforeAdd(t *testing.T) {
	var req NetworkConfigRequest
	req.Services.Hotspot = true
	req.Bridge.Ports = []string{"ether2"}
	req.WANInterface = "ether1"
	ops := NetworkConfigOps(req, "syn-test")
	detached, added := false, false
	for _, op := range ops {
		if op.Menu != "/interface/bridge/port" {
			continue
		}
		switch op.Action {
		case OpActionRemoveWhere:
			if op.Match["interface"] == "ether2" {
				if added {
					t.Fatal("detach must run before the port add")
				}
				detached = true
			}
		case OpActionAdd:
			if op.Params["interface"] != "ether2" {
				continue
			}
			if op.Optional {
				t.Fatal("a rejected port add must fail the apply")
			}
			if !detached {
				t.Fatal("ether2 must be removed from its current bridge before it is added")
			}
			added = true
		}
	}
	if !detached || !added {
		t.Fatalf("detach=%v add=%v", detached, added)
	}
}

func TestNetworkConfigUnselectedRadioStaysOffVLAN(t *testing.T) {
	var req NetworkConfigRequest
	req.Services.Hotspot = true
	req.Bridge.Ports = []string{"ether2"}
	req.WANInterface = "ether1"
	req.WiFi.Enabled = true
	req.WiFi.Interface = "wlan1"
	for _, op := range NetworkConfigOps(req, "syn-test") {
		if op.Menu == "/interface/bridge/vlan" && strings.Contains(op.Params["untagged"], "wlan1") {
			t.Fatalf("unselected radio joined the VLAN table: %+v", op.Params)
		}
		if op.Menu == "/interface/bridge/port" && op.Params["interface"] == "wlan1" {
			t.Fatalf("unselected radio was added as a bridge port: %+v", op.Params)
		}
	}
}

func TestFilterBridgePorts(t *testing.T) {
	got := filterBridgePorts([]string{"ether1", "ether2", "ether2", "evil;drop", "lo", "bridge-syntropy-mgmt", "wg-syntropy", "wlan1"}, "ether1")
	if len(got) != 2 || got[0] != "ether2" || got[1] != "wlan1" {
		t.Fatalf("unexpected %v", got)
	}
}

func TestNetworkConfigOpsNoServerProfileStatusPage(t *testing.T) {
	req := NetworkConfigRequest{}
	req.Services.Hotspot = true
	req.Hotspot.GatewayCIDR = "10.10.0.1/24"
	req.Bridge.Ports = []string{"ether2"}
	req.WANInterface = "ether1"
	ops := NetworkConfigOps(req, "syn-test")
	seen := false
	for _, op := range ops {
		if op.Menu == "/ip/hotspot/profile" {
			seen = true
			if _, bad := op.Params["open-status-page"]; bad {
				t.Fatalf("open-status-page is a user-profile param; server profile op: %+v", op)
			}
		}
	}
	if !seen {
		t.Fatal("expected hotspot profile ops")
	}
}

// RouterOS API has no /ip/hotspot/user-profile ("no such command prefix").
func TestNoLegacyUserProfileMenu(t *testing.T) {
	req := NetworkConfigRequest{}
	req.Services.Hotspot = true
	req.Hotspot.GatewayCIDR = "10.10.0.1/24"
	req.Bridge.Ports = []string{"ether2"}
	req.WANInterface = "ether1"
	for _, op := range NetworkConfigOps(req, "syn-test") {
		if op.Menu == "/ip/hotspot/user-profile" {
			t.Fatalf("legacy menu in op %+v", op)
		}
	}
}
