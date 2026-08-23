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
	// Bridge: remove_where before add (idempotent convergence)
	bridgeIdx, bridgeAdd := -1, -1
	for i, op := range ops {
		if op.Menu == "/interface/bridge" && op.Action == OpActionRemoveWhere && bridgeIdx < 0 {
			bridgeIdx = i
		}
		if op.Menu == "/interface/bridge" && op.Action == OpActionAdd {
			bridgeAdd = i
		}
	}
	if bridgeIdx < 0 || bridgeAdd < 0 || bridgeIdx > bridgeAdd {
		t.Fatal("bridge remove→add order broken")
	}
	// Hotspot profile add carries dns-name + login-by
	foundProfile := false
	for _, op := range ops {
		if op.Menu == "/ip/hotspot/profile" && op.Action == OpActionAdd {
			foundProfile = true
			if op.Params["dns-name"] != "myhotspot.wifi" || op.Params["use-radius"] != "yes" ||
				op.Params["login-by"] != "http-pap,http-chap,cookie,mac-cookie" {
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
		"/ip/hotspot/walled-garden", "/ip/hotspot/walled-garden/ip",
		"/ip/firewall/filter", "/ip/firewall/nat", "/ip/firewall/address-list", "/ip/firewall/mangle",
		"/ip/dns/static", "/interface/bridge", "/interface/bridge/port",
		"/interface/wireless", "/interface/wireless/security-profiles",
		"/interface/wifi", "/interface/wifi/security-profiles", "/interface/wifi/security",
		"/interface/wifi/configuration", "/interface/list", "/interface/list/member",
		"/interface/pppoe-server/server", "/ppp/profile", "/ppp/pppoe-server",
		"/system/scheduler", "/system/graphing/resource", "/system/ntp/client",
		"/system/identity", "/system/reboot":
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
