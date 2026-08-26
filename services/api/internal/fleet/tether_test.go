package fleet

import (
	"strings"
	"testing"
)

func TestWriteSingleDeviceEnforcement(t *testing.T) {
	var b strings.Builder
	WriteSingleDeviceEnforcement(&b, "bridge-syntropy-hs")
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
		"shared-users=unlimited",
		"keepalive-timeout=none",
		"status-autorefresh=none",
		"addresses-per-mac=1",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(rsc, "ttl=64 ") || strings.Contains(rsc, "syntropy-tether-ttl64") {
		t.Fatal("must not drop native un-tethered ttl=64 packets")
	}
}

func TestWriteSingleDeviceEnforcementDefaultBridge(t *testing.T) {
	var b strings.Builder
	WriteSingleDeviceEnforcement(&b, "")
	if !strings.Contains(b.String(), "out-interface=bridge-syntropy-hs") {
		t.Fatal("empty bridge should default to bridge-syntropy-hs")
	}
}
