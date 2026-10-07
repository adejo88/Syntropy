package fleet

import (
	"strings"
	"testing"
)

func TestWriteSingleDeviceEnforcement(t *testing.T) {
	var b strings.Builder
	WriteSingleDeviceEnforcement(&b, "bridge-syntropy-hs", true)
	rsc := b.String()
	for _, want := range []string{
		"syntropy-tether-ttl1",
		"new-ttl=set:1",
		"chain=postrouting",
		"out-interface=bridge-syntropy-hs",
		"syntropy-tether-ttl63",
		"syntropy-tether-ttl127",
		"syntropy-tether-ttl254",
		"ttl=equal:254",
		"syntropy-tether-drop",
		"in-interface=bridge-syntropy-hs",
		// EN-07: v6 tether ADDS are gone (v6 forward is drop-all — dead code),
		// but the scoped cleanup for older renders stays.
		"ipv6 firewall mangle remove [find comment~\\\"syntropy-tether-\\\"]",
		"shared-users=1", // HP-15: the 1dev tier is shared-users=1
		// EN-09: the factory default profile fails closed (one device) when
		// RADIUS returns no Mikrotik-Group.
		"set [find name=default] shared-users=1",
		"keepalive-timeout=none",
		"status-autorefresh=none",
		"addresses-per-mac=1",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(rsc, "tether6-hl") || strings.Contains(rsc, "syntropy-tether6-drop\"") {
		t.Error("EN-07: dead v6 tether rules must not be emitted anymore")
	}
	if strings.Contains(rsc, "shared-users=unlimited") {
		t.Error("EN-09: default profile must not be widened to unlimited")
	}
	// HP-11: enabled run must not carry the disabled marker on tether rules
	if strings.Contains(rsc, "disabled=yes comment=syntropy-tether-ttl1") {
		t.Fatal("enabled anti-sharing rules must not be disabled")
	}
	if strings.Contains(rsc, "ttl=64 ") || strings.Contains(rsc, "syntropy-tether-ttl64") {
		t.Fatal("must not drop native un-tethered ttl=64 packets")
	}
}

func TestWriteSingleDeviceEnforcementDisabledDefault(t *testing.T) {
	var b strings.Builder
	WriteSingleDeviceEnforcement(&b, "bridge-syntropy-hs", false)
	rsc := b.String()
	if !strings.Contains(rsc, "disabled=yes comment=syntropy-tether-ttl1") {
		t.Fatal("safe default must ship tether rules disabled")
	}
	if strings.Contains(rsc, "Syntropy-Mgmt1!") || strings.Contains(rsc, "Syntropy-") && strings.Contains(rsc, "mgmt SSID") {
		t.Fatal("derived mgmt passwords must not appear (audit L3)")
	}
}

func TestWriteSingleDeviceEnforcementDefaultBridge(t *testing.T) {
	var b strings.Builder
	WriteSingleDeviceEnforcement(&b, "", false)
	if !strings.Contains(b.String(), "out-interface=bridge-syntropy-hs") {
		t.Fatal("empty bridge should default to bridge-syntropy-hs")
	}
}
