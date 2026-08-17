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
		"ssid=\"HixNet WiFi\"",
		"syntropy-tether",
		"syn-test",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("network rsc missing %q", want)
		}
	}
	if strings.Contains(rsc, "interface=ether1 comment=syntropy-hs-port") {
		t.Fatal("WAN ether1 must not be added as bridge port")
	}
	if !strings.Contains(rsc, "security-profiles add name=syntropy-hs-open") {
		t.Fatal("captive SSID must use a dedicated open profile")
	}
	if strings.Contains(rsc, "security-profiles set [find default] mode=none") {
		t.Fatal("must not open the default wireless security profile")
	}
	if len(report) < 5 {
		t.Fatalf("expected multi-item apply report, got %d", len(report))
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
	if !strings.Contains(rsc, "dns-name=shop.wifi") {
		t.Fatal("hotspot dns-name missing")
	}
	if !strings.Contains(rsc, "interface=ether2 comment=syntropy-hs-port") {
		t.Fatal("complete kit should attach ether2")
	}
	if strings.Contains(rsc, "interface=ether1 comment=syntropy-hs-port") {
		t.Fatal("must not bridge WAN")
	}
	if !strings.Contains(rsc, `ssid="Shop Free"`) {
		t.Fatal("wifi ssid missing")
	}
}

func TestFilterBridgePorts(t *testing.T) {
	got := filterBridgePorts([]string{"ether1", "ether2", "ether2", "evil;drop", "wlan1"}, "ether1")
	if len(got) != 2 || got[0] != "ether2" || got[1] != "wlan1" {
		t.Fatalf("unexpected %v", got)
	}
}
