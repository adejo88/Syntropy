package fleet

import (
	"strings"
	"testing"
)

func networkTestRequest() NetworkConfigRequest {
	var req NetworkConfigRequest
	req.Services.Hotspot = true
	req.Services.PPPoE = true
	req.Hotspot.AntiSharing = true
	req.Hotspot.DNSName = "myhotspot.wifi"
	req.Bridge.Ports = []string{"ether2", "ether3", "ether1", "wlan1"}
	req.WANInterface = "ether1"
	req.WiFi.Enabled = true
	req.WiFi.SSID = "HixNet WiFi"
	req.PPPoE.Enabled = true
	return req
}

func TestNetworkConfigOps(t *testing.T) {
	ops := NetworkConfigOps(networkTestRequest(), "syn-test")
	if len(ops) == 0 {
		t.Fatal("expected ops")
	}
	// WAN must never be bridged
	for _, op := range ops {
		if op.Menu == "/interface/bridge/port" && op.Params["interface"] == "ether1" {
			t.Fatal("WAN ether1 must not be a bridge port op")
		}
	}
	// Bridge must be retuned in place. Removing it orphans DHCP and firewall
	// rules that RouterOS bound to the old interface id.
	bridgeSet, bridgeAdd, bridgeRemove := false, false, false
	for _, op := range ops {
		if op.Menu != "/interface/bridge" {
			continue
		}
		switch op.Action {
		case OpActionSet:
			bridgeSet = op.Params["arp"] == "proxy-arp"
		case OpActionAdd:
			bridgeAdd = op.Optional && op.Params["arp"] == "proxy-arp"
		case OpActionRemoveWhere:
			bridgeRemove = true
		}
	}
	if !bridgeSet || !bridgeAdd || bridgeRemove {
		t.Fatal("hotspot bridge must be set in place with proxy-arp, never removed")
	}
	// Hotspot profile add carries dns-name + login-by
	foundProfile := false
	for _, op := range ops {
		if op.Menu == "/ip/hotspot/profile" && op.Action == OpActionAdd {
			foundProfile = true
			if op.Params["dns-name"] != "myhotspot.wifi" || op.Params["use-radius"] != "yes" ||
				op.Params["login-by"] != "http-pap,cookie,mac-cookie" {
				t.Fatalf("profile params wrong: %v", op.Params)
			}
		}
		if !allowedMenuKey(op.Menu) {
			t.Fatalf("op menu %q is not on the hub-agent allow-list", op.Menu)
		}
	}
	if !foundProfile {
		t.Fatal("hotspot profile add missing")
	}
	// Anti-sharing tether ops present
	ttl1 := 0
	for _, op := range ops {
		if op.Match["comment"] == "syntropy-tether-ttl1" || op.Params["comment"] == "syntropy-tether-ttl1" {
			ttl1++
		}
	}
	if ttl1 != 2 { // remove_where + add pair share the same comment
		t.Fatalf("expected ttl1 remove+add pair, got %d", ttl1)
	}
	// Identity + NTP sets
	hasNTP, hasIdentity := false, false
	for _, op := range ops {
		if op.Menu == "/system/ntp/client" && op.Action == OpActionSet {
			hasNTP = true
		}
		if op.Menu == "/system/identity" && op.Action == OpActionSet && op.Params["name"] == "syn-test" {
			hasIdentity = true
		}
	}
	if !hasNTP || !hasIdentity {
		t.Fatalf("ntp=%v identity=%v", hasNTP, hasIdentity)
	}
}

// allowedMenuKey mirrors the hub-agent allow-list so builder drift fails tests here.
func allowedMenuKey(menu string) bool {
	switch menu {
	case "/ip/pool", "/ip/address", "/ip/dhcp-server/network", "/ip/dhcp-server/option",
		"/ip/dhcp-server", "/ip/hotspot", "/ip/hotspot/profile", "/ip/hotspot/user-profile",
		"/ip/hotspot/walled-garden", "/ip/hotspot/walled-garden/ip", "/ip/hotspot/ip-binding",
		"/ip/firewall/filter", "/ip/firewall/nat", "/ip/firewall/address-list", "/ip/firewall/mangle",
		"/ip/dns/static", "/interface/bridge", "/interface/bridge/port",
		"/interface/wireless", "/interface/wireless/security-profiles",
		"/interface/wifi", "/interface/wifi/security-profiles", "/interface/wifi/security",
		"/interface/wifi/configuration", "/interface/list", "/interface/list/member",
		"/interface/pppoe-server/server", "/ppp/profile", "/ppp/pppoe-server",
		"/system/scheduler", "/system/graphing/resource", "/system/ntp/client",
		"/system/identity", "/system/reboot", "/radius/incoming":
		return true
	}
	return false
}

func TestOpsToRSC(t *testing.T) {
	rsc := opsToRSC([]ConfigOp{
		rmWhere("/interface/bridge/port", map[string]string{"comment": "syntropy-hs-port"}),
		addOp("/interface/bridge/port", map[string]string{"bridge": "b1", "interface": "ether2", "comment": "syntropy-hs-port"}),
		setOp("/ip/hotspot/profile", map[string]string{"name": "syntropy-profile"}, map[string]string{"open-status-page": "http-login"}),
		setOp("/system/identity", nil, map[string]string{"name": "syn-1"}),
		addOp("/interface/wifi/security", map[string]string{"name": "syntropy-open-sec", "authentication-types": ""}),
		addOp("/interface/wireless/security-profiles", map[string]string{"name": "syntropy-hs-open", "mode": "none"}),
		{Menu: "/system/reboot", Action: OpActionReboot},
	})
	for _, want := range []string{
		"/interface bridge port remove [find comment=syntropy-hs-port]",
		`/interface bridge port add bridge=b1 comment=syntropy-hs-port interface=ether2`,
		`/ip hotspot profile set [find name=syntropy-profile] open-status-page=http-login`,
		"/system identity set name=syn-1",
		`/interface wifi security add name=syntropy-open-sec authentication-types=""`,
		"/interface wireless security-profiles add name=syntropy-hs-open mode=none",
		"/system reboot\n",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("opsToRSC missing %q in:\n%s", want, rsc)
		}
	}
}

func TestQuoteRSCVal(t *testing.T) {
	cases := map[string]string{
		"HixNet WiFi": `"HixNet WiFi"`,
		"":            `""`,
		"plain":       "plain",
		`say"hi`:      `"say\"hi"`,
	}
	for in, want := range cases {
		if got := quoteRSCVal(in); got != want {
			t.Errorf("quoteRSCVal(%q)=%q want %q", in, got, want)
		}
	}
}

func TestRenderNetworkConfigRSCDerivedFromOps(t *testing.T) {
	req := networkTestRequest()
	rsc, _ := RenderNetworkConfigRSC(req, "syn-test")
	wantDerived := opsToRSC(NetworkConfigOps(req, "syn-test"))
	if !strings.Contains(rsc, wantDerived) {
		t.Fatal("RenderNetworkConfigRSC must embed opsToRSC(NetworkConfigOps(...)) verbatim (single source of truth)")
	}
}

func TestRebootOpsAndTetherEnableOps(t *testing.T) {
	reboot := RebootOps()
	if len(reboot) != 1 || reboot[0].Menu != "/system/reboot" || reboot[0].Action != OpActionReboot {
		t.Fatalf("reboot ops wrong: %+v", reboot)
	}
	tether := TetherEnableOps()
	if len(tether) == 0 {
		t.Fatal("tether ops empty")
	}
	for _, op := range tether {
		if !allowedMenuKey(op.Menu) {
			t.Fatalf("tether op menu %q not allowed", op.Menu)
		}
	}
	sawTTL1 := false
	for _, op := range tether {
		if op.Params["new-ttl"] == "set:1" {
			sawTTL1 = true
		}
	}
	if !sawTTL1 {
		t.Fatal("tether ops must include TTL=1 postrouting rule")
	}
}

// RB-06/07/08/09: the full pack carries the MT-06 remainder, guest hygiene,
// the guarded admin-disable, and marks hotspot-scoped ops optional so a
// vpn_only board degrades them instead of failing the batch.
func TestHardeningPackFull(t *testing.T) {
	ops := HardeningPackFull(HardeningPackParams{
		MgmtSubnet:  "10.66.0.0/24",
		OOBMgmtCIDR: "192.168.88.0/24",
		HubAddress:  "10.66.0.1",
	})
	type op struct {
		menu, action string
		params       map[string]string
	}
	var lines []string
	for _, o := range ops {
		lines = append(lines, renderOpLine(o))
	}
	joined := strings.Join(lines, "\n")
	// paramExpr renders keys alphabetically (name hoisted) — assert that order.
	for _, want := range []string{
		"/ip service set [find name=winbox] available-from=10.66.0.0/24,192.168.88.0/24",
		"/ip service set [find name=ssh] available-from=10.66.0.0/24,192.168.88.0/24",
		"/ip service set [find name=api] available-from=10.66.0.0/24",
		"/tool romon set enabled=no",
		"/ip settings set tcp-syncookies=yes",
		"add action=accept chain=input comment=syntropy-coa-in dst-port=3799 in-interface=wg-syntropy protocol=udp src-address=10.66.0.1",
		"add action=drop chain=forward comment=syntropy-block-smtp dst-port=25 in-interface=bridge-syntropy-hs out-interface-list=WAN protocol=tcp",
		"add action=drop chain=input comment=syntropy-drop-rogue-dhcp in-interface=bridge-syntropy-hs protocol=udp src-port=67",
		"tls-host=use-application-dns.net",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("full pack missing %q", want)
		}
	}
	// The guarded disable never rides the main batch (edge user lacks the
	// password policy — device-verified 2026-10-04); it travels via
	// PushGuardedAdminDisable as the named admin. available-from assertions.
	opsNoAdmin := HardeningPackFull(HardeningPackParams{MgmtSubnet: "10.66.0.0/24"})
	joinedNoAdmin := strings.Join(func() []string {
		out := make([]string, 0, len(opsNoAdmin))
		for _, o := range opsNoAdmin {
			out = append(out, renderOpLine(o))
		}
		return out
	}(), "\n")
	for _, want := range []string{
		"/ip service set [find name=winbox] available-from=10.66.0.0/24,192.168.88.0/24",
		"/ip service set [find name=ssh] available-from=10.66.0.0/24,192.168.88.0/24",
		"/ip service set [find name=api] available-from=10.66.0.0/24",
	} {
		if !strings.Contains(joinedNoAdmin, want) {
			t.Errorf("pack missing %q", want)
		}
	}
	if strings.Contains(joinedNoAdmin, "disabled=yes") {
		t.Fatal("factory admin must never be disabled without the named credential")
	}
	// Hotspot-scoped ops are optional so vpn_only boards degrade to notes.
	for _, o := range opsNoAdmin {
		if o.Params["in-interface"] == "bridge-syntropy-hs" && !o.Optional {
			t.Errorf("hotspot-bridge op %v must be Optional (vpn_only safety)", o.Params)
		}
	}
	// The guarded disable travels via PushGuardedAdminDisable (named-admin
	// auth), never inside the main batch — the RSC fallback must not carry it.
	rsc := opsToRSC(ops)
	if strings.Contains(rsc, "disabled=yes") {
		t.Error("RSC fallback must not disable the factory admin (RB-08 separation)")
	}
}
