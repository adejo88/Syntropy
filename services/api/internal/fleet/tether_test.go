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
		"syntropy-tether6-hl1",
		"shared-users=1", // HP-15: the 1dev tier is shared-users=1
		"keepalive-timeout=none",
		"status-autorefresh=none",
		"addresses-per-mac=1",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("missing %q", want)
		}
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
