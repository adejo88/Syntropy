package fleet

import (
	"fmt"
	"strings"
	"testing"
)

func TestRenderRSCFullZeroTouch(t *testing.T) {
	rsc := RenderRSC(BootstrapParams{
		NasIdentifier:       "syn-abc123",
		PortalSlug:          "lab-gate",
		RouterID:            "550e8400-e29b-41d4-a716-446655440000",
		Mode:                BootstrapModeFull,
		RadiusHost:          "radius.syntropy.io",
		RadiusSecret:        "secret",
		RadiusSrcAddress:    "10.66.0.5",
		RadiusOverWG:        false,
		WGPrivateKey:        "PRIV",
		WGPublicKey:         "PUB",
		WGEndpoint:          "hub.syntropy.io:51820",
		WGAllowedIP:         "10.66.0.5/32",
		WGHubPublicKey:      "HUBPUB",
		PortalHost:          "gate.syntropy.io",
		APIHost:             "api.syntropy.io",
		PersistentKeepalive: 25,
		IncludeSecrets:      true,
		TelemetryURL:        "http://gate.syntropy.io/v1/edge/telemetry/tokentest",
		ROSAPIUser:          "syntropy-edge",
		ROSAPIPass:          "pass123456",
	})

	// Critical: peer allowed-address must be mgmt subnet, not local /32
	if strings.Contains(rsc, "add allowed-address=10.66.0.5/32") {
		t.Fatal("peer allowed-address must not be the local tunnel /32")
	}
	if !strings.Contains(rsc, "allowed-address=10.66.0.0/24") {
		t.Fatal("peer allowed-address should be mgmt subnet 10.66.0.0/24")
	}
	// Local address still on the interface
	if !strings.Contains(rsc, "address=10.66.0.5/32 interface=wg-syntropy") {
		t.Fatal("local WG address missing")
	}

	// Lockout-safe: local OOB remains reachable
	if !strings.Contains(rsc, "192.168.88.0/24") {
		t.Fatal("local OOB mgmt fallback missing")
	}
	if strings.Contains(rsc, "/ip service set winbox address=") ||
		strings.Contains(rsc, "/ip service set ssh address=") {
		t.Fatal("must not restrict Winbox/SSH listen-address during bootstrap (drops Ethernet install)")
	}

	// Zero-touch network pieces for Captive Hotspot
	for _, want := range []string{
		"persistent-keepalive=25s",
		"syn-abc123",
		"bridge-syntropy-hs",
		"on-error={}",
		"private-key=\"PRIV\"",
		"Syntropy bootstrap v9.0",
		"Full Captive Hotspot Mode",
		"/radius add service=hotspot,ppp address=radius.syntropy.io",
		"secret=\"secret\"",
		"/radius incoming set accept=yes port=3799",
		"/ip hotspot profile add name=syntropy-profile use-radius=yes",
		"login-by=http-pap,cookie,mac-cookie",
		"/ip hotspot add name=hs-syntropy interface=bridge-syntropy-hs profile=syntropy-profile",
		"code=114 value=\"'https://gate.syntropy.io/v1/captive/lab-gate'\"",
		"comment=syntropy-capport",
		"dst-host=gate.syntropy.io",
		"dst-host=api.syntropy.io",
		"dst-host=paystack.com",
		"dst-host=*.monnify.com",
		"dst-host=*.opaycheckout.com",
		"syntropy-tether-ttl1",
		"syntropy-coa-in",
		"syntropy-drop-wan-new",
		"syntropy-drop-invalid",
		"dst-port=22,8291,8728,8729",
		"ng.pool.ntp.org",
		"/ip dhcp-client",
		"address=10.10.0.1/24",
		"name=hs-pool",
		"name=hs-dhcp",
		"action=masquerade",
		"/interface list member add list=WAN",
		"/system ntp client servers remove [find]",
		"comment=syntropy-drop-invalid",
		"comment=syntropy-input-est",
		"/ip dns set servers=",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("rsc missing %q", want)
		}
	}

	// DNS must appear before WireGuard peer (endpoint hostname resolve)
	dnsIdx := strings.Index(rsc, "/ip dns set servers=")
	wgPeerIdx := strings.Index(rsc, "/interface wireguard peers add")
	if dnsIdx < 0 || wgPeerIdx < 0 || dnsIdx > wgPeerIdx {
		t.Fatal("static DNS must be configured before WireGuard peer add")
	}
	waitIdx := strings.Index(rsc, "status=bound")
	if waitIdx < 0 || waitIdx > wgPeerIdx {
		t.Fatal("must wait for WAN DHCP bound before WireGuard peer add")
	}

	// Captive probe hosts must NOT be in walled garden (must be intercepted)
	for _, probeHost := range []string{"captive.apple.com", "connectivitycheck.gstatic.com", "www.msftconnecttest.com"} {
		if strings.Contains(rsc, "dst-host="+probeHost) {
			t.Fatalf("captive probe host %s must NOT be in walled garden", probeHost)
		}
	}
}

func TestFetchImportCommands(t *testing.T) {
	cmd := FetchImportCommand("https://gate.syntropy.io/v1/bootstrap/tok/rsc", "syntropy-bootstrap.rsc", "ether1", true)
	for _, want := range []string{
		"/tool fetch url=\"https://gate.syntropy.io/v1/bootstrap/tok/rsc\"",
		"mode=https",
		"check-certificate=no",
		"/import file-name=syntropy-bootstrap.rsc verbose=yes",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("zero-touch command missing %q", want)
		}
	}
	if strings.Contains(cmd, "\n") {
		t.Fatal("zero-touch command must be a single line for reliable terminal paste")
	}
}

func TestRenderRSCKeepsEthernetManagement(t *testing.T) {
	rsc := RenderRSC(BootstrapParams{
		NasIdentifier:  "syn-abc123",
		Mode:           BootstrapModeFull,
		RadiusHost:     "radius.syntropy.io",
		WGEndpoint:     "hub.syntropy.io:51820",
		WGAllowedIP:    "10.66.0.5/32",
		WGHubPublicKey: "HUBPUB",
		PortalHost:     "gate.syntropy.io",
		APIHost:        "api.syntropy.io",
	})

	for _, eth := range []string{"ether2", "ether3", "ether4", "ether5"} {
		want := fmt.Sprintf("list=SYNTROPY-MGMT interface=%s", eth)
		if !strings.Contains(rsc, want) {
			t.Fatalf("missing management member %s", eth)
		}
	}
}

func TestRenderRSCVPNOnlyOmitsLAN(t *testing.T) {
	rsc := RenderRSC(BootstrapParams{
		NasIdentifier:  "syn-abc123",
		PortalSlug:     "lab-gate",
		Mode:           BootstrapModeVPNOnly,
		WGPrivateKey:   "PRIV",
		WGEndpoint:     "hub.syntropy.io:51820",
		WGAllowedIP:    "10.66.0.5/32",
		WGHubPublicKey: "HUBPUB",
		IncludeSecrets: true,
	})
	if !strings.Contains(rsc, "wg-syntropy") {
		t.Fatal("vpn-only should still configure wireguard")
	}
	if !strings.Contains(rsc, "allowed-address=10.66.0.0/24") {
		t.Fatal("vpn-only peer allowed-address still needs mgmt subnet")
	}
	if strings.Contains(rsc, "name=hs-dhcp") {
		t.Fatal("vpn-only should not configure LAN DHCP server")
	}
}

func TestRenderRSCOmitsSecretsWhenNotIncluded(t *testing.T) {
	rsc := RenderRSC(BootstrapParams{
		NasIdentifier:  "syn-abc123",
		Mode:           BootstrapModeFull,
		WGEndpoint:     "hub.syntropy.io:51820",
		WGAllowedIP:    "10.66.0.5/32",
		WGHubPublicKey: "HUBPUB",
		IncludeSecrets: false,
	})
	if strings.Contains(rsc, "private-key=\"") {
		t.Fatal("should omit private-key when IncludeSecrets=false")
	}
}

func TestHostOnlyNoPort(t *testing.T) {
	cases := map[string]string{
		"https://portal.campus.local:3000/p/x": "portal.campus.local",
		"gate.syntropy.io":                     "gate.syntropy.io",
		"http://localhost:3000":                "localhost",
		"api.syntropy.io/v1":                   "api.syntropy.io",
	}
	for in, want := range cases {
		if got := hostOnlyNoPort(in); got != want {
			t.Errorf("hostOnlyNoPort(%q)=%q want %q", in, got, want)
		}
	}
}

func TestDeriveMgmtSubnet(t *testing.T) {
	if got := deriveMgmtSubnet("10.66.0.5/32"); got != "10.66.0.0/24" {
		t.Fatalf("got %s", got)
	}
	if got := deriveMgmtSubnet("10.0.0.2/32"); got != "10.0.0.0/24" {
		t.Fatalf("got %s want 10.0.0.0/24", got)
	}
}

func TestRenderRSCStructureAndBraceMatching(t *testing.T) {
	rsc := RenderRSC(BootstrapParams{
		NasIdentifier:  "syn-test-nas",
		PortalSlug:     "my-site",
		Mode:           BootstrapModeFull,
		RadiusHost:     "radius.example.com",
		RadiusSecret:   "mysecret123",
		WGPrivateKey:   "KEY==",
		WGPublicKey:    "PUB==",
		WGEndpoint:     "hub.example.com:51820",
		WGAllowedIP:    "10.66.0.12/32",
		WGHubPublicKey: "HUBPUB==",
		PortalHost:     "gate.example.com",
		APIHost:        "api.example.com",
		IncludeSecrets: true,
		TelemetryURL:   "http://gate.example.com/v1/edge/telemetry/tok",
		ROSAPIUser:     "syntropy-edge",
		ROSAPIPass:     "pass@123",
	})

	// Check balanced braces {}
	openCount := 0
	for _, ch := range rsc {
		if ch == '{' {
			openCount++
		} else if ch == '}' {
			openCount--
		}
		if openCount < 0 {
			t.Fatal("found closing brace '}' before matching opening brace '{'")
		}
	}
	if openCount != 0 {
		t.Fatalf("unbalanced braces in rendered RSC script (unmatched opens: %d)", openCount)
	}
}

func TestCanonicalWalledGarden(t *testing.T) {
	wg := CanonicalWalledGarden("portal.example.com", "api.example.com")
	foundPortal := false
	foundAPI := false
	foundPaystack := false
	foundMonnify := false

	for _, entry := range wg {
		if entry.Host == "portal.example.com" {
			foundPortal = true
		}
		if entry.Host == "api.example.com" {
			foundAPI = true
		}
		if strings.Contains(entry.Host, "paystack") {
			foundPaystack = true
		}
		if strings.Contains(entry.Host, "monnify") {
			foundMonnify = true
		}
		if strings.Contains(entry.Host, "apple.com") || strings.Contains(entry.Host, "gstatic.com") {
			t.Fatalf("captive probe host %s must NOT be in walled garden", entry.Host)
		}
	}

	if !foundPortal || !foundAPI || !foundPaystack || !foundMonnify {
		t.Fatalf("canonical walled garden missing essential hosts: portal=%v api=%v paystack=%v monnify=%v",
			foundPortal, foundAPI, foundPaystack, foundMonnify)
	}
}
