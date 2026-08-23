package fleet

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAntiSharingEnabledFromDesired(t *testing.T) {
	if AntiSharingEnabled(nil) {
		t.Fatal("nil desired config must be false")
	}
	if AntiSharingEnabled(json.RawMessage(`{}`)) {
		t.Fatal("empty object must be false")
	}
	if AntiSharingEnabled(json.RawMessage(`not-json`)) {
		t.Fatal("invalid json must be false")
	}
	on := json.RawMessage(`{"hotspot":{"anti_sharing":true},"services":{"hotspot":true}}`)
	if !AntiSharingEnabled(on) {
		t.Fatal("anti_sharing true must be detected")
	}
	off := json.RawMessage(`{"hotspot":{"anti_sharing":false}}`)
	if AntiSharingEnabled(off) {
		t.Fatal("anti_sharing false must stay off")
	}
}

func TestRenderRebootRSC(t *testing.T) {
	rsc := RenderRebootRSC()
	for _, want := range []string{
		"/system reboot",
		"SYNTROPY",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("reboot rsc missing %q", want)
		}
	}
	if strings.Contains(rsc, "/system reset-configuration") {
		t.Fatal("reboot must not factory-reset")
	}
}

func TestCanHardDeleteRouter(t *testing.T) {
	if CanHardDeleteRouter(1, 0) {
		t.Fatal("active entitlements block hard delete")
	}
	if CanHardDeleteRouter(0, 1) {
		t.Fatal("payment history blocks hard delete")
	}
	if !CanHardDeleteRouter(0, 0) {
		t.Fatal("empty history should allow hard delete")
	}
}
