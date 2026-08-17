package fleet

import (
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
		RadiusOverWG:        false, // KD-HLD-14 default: public Auth/Acct
		WGPrivateKey:        "PRIV",
		WGPublicKey:         "PUB",
		WGEndpoint:          "hub.syntropy.io:51820",
		WGAllowedIP:         "10.66.0.5/32",
		WGHubPublicKey:      "HUBPUB",
		HotspotLoginBase:    "http://10.10.0.1/login",
		PortalHost:          "gate.syntropy.io",
		APIHost:             "api.syntropy.io",
		PersistentKeepalive: 25,
		IncludeSecrets:      true,
		TelemetryURL:        "http://gate.syntropy.io/v1/edge/telemetry/tokentest",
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

	// Lockout-safe service allow list
	if !strings.Contains(rsc, "192.168.88.0/24") {
		t.Fatal("local OOB mgmt fallback missing from service address")
	}
	if !strings.Contains(rsc, "address=10.66.0.0/24,192.168.88.0/24") {
		t.Fatal("winbox/ssh should allow WG + local OOB")
	}

	// Hybrid AAA: no RADIUS src-address by default
	if strings.Contains(rsc, "src-address=10.66.0.5") {
		t.Fatal("default hybrid AAA must not set RADIUS src-address to WG IP")
	}

	// Zero-touch network pieces
	for _, want := range []string{
		"persistent-keepalive=25s",
		"syn-abc123",
		"radius.syntropy.io",
		"gate.syntropy.io",
		"api.syntropy.io",
		"captive.apple.com",
		"connectivitycheck.gstatic.com",
		"www.msftconnecttest.com",
		"*.paystack.com",
		"bridge-syntropy-hs",
		"on-error={}",
		"private-key=\"PRIV\"",
		"Syntropy bootstrap v8.3",
		"syntropy-coa-in",
		"syntropy-drop-wan-new",
		"syntropy-drop-invalid",
		"syntropy-hs-dns",
		"dst-port=22,8291,8728,8729",
		"ng.pool.ntp.org",
		"/ip dhcp-client",
		"address=10.10.0.1/24",
		"name=hs-pool",
		"name=hs-dhcp",
		"action=masquerade",
		"name=hs-syntropy",
		"profile=syntropy-profile",
		"name=syntropy-profile",
		"syntropy-hs-auth",
		"syntropy-hs-default-deny",
		"/interface list member add list=WAN",
		"/system ntp client servers remove [find]",
		// v8.2: forward-order after wipe (no place-before on empty chains)
		"comment=syntropy-drop-invalid",
		"comment=syntropy-input-est",
		"/ip dns set servers=",
		"comment=syntropy-gate",
		"comment=syntropy-api",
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

	// After full wipe, place-before=0 is "no such item" — use forward order only
	if strings.Contains(rsc, "place-before=0") {
		t.Fatal("must not use place-before=0 after emptying firewall chains")
	}
	if strings.Contains(rsc, `/ip firewall filter move [find comment~"syntropy-"] 0`) {
		t.Fatal("must not bulk-move firewall rules; forward-order add after wipe is preferred")
	}
	// Invalid/est rules should appear before accept rules in the generated script
	invIdx := strings.Index(rsc, "comment=syntropy-drop-invalid")
	estIdx := strings.Index(rsc, "comment=syntropy-input-est")
	wgListenIdx := strings.Index(rsc, "comment=syntropy-wg-listen")
	if invIdx < 0 || estIdx < 0 || wgListenIdx < 0 || invIdx > estIdx || estIdx > wgListenIdx {
		t.Fatal("firewall rules must be added invalid → est → wg (forward order)")
	}
	// Hotspot add must not pass comment= (unsupported on many ROS 7 builds)
	if strings.Contains(rsc, "/ip hotspot add") && strings.Contains(rsc, "idle-timeout=5m comment=") {
		t.Fatal("/ip hotspot add must not include comment= parameter")
	}
	// Free-internet bypass: never blanket-accept forward from HS bridge to WAN
	if strings.Contains(rsc, "comment=syntropy-forward-hs") && strings.Contains(rsc, "action=accept in-interface=") {
		// allow only the auth matcher form
		if strings.Contains(rsc, "out-interface=ether1 comment=syntropy-forward-hs") {
			t.Fatal("must not accept-all forward from hotspot bridge to WAN (free internet)")
		}
	}
	if !strings.Contains(rsc, "hotspot=auth comment=syntropy-hs-auth") {
		t.Fatal("must accept forward only for Hotspot-authenticated hosts")
	}
	if !strings.Contains(rsc, "comment=syntropy-hs-default-deny") {
		t.Fatal("must default-deny forward from hotspot bridge")
	}
	if !strings.Contains(rsc, "ip-binding remove [find type=bypassed]") {
		t.Fatal("must clear bypassed IP bindings so nobody gets free internet")
	}
	if !strings.Contains(rsc, "use-radius=yes") {
		t.Fatal("hotspot profile must use RADIUS")
	}
	// Factory-safe WAN DHCP cleanup
	if !strings.Contains(rsc, "/ip dhcp-client remove [find interface=ether1]") {
		t.Fatal("must remove any DHCP client on WAN interface, not only comment=syntropy-wan")
	}
	if !strings.Contains(rsc, "use-peer-dns=no") {
		t.Fatal("WAN DHCP client must use-peer-dns=no so static resolvers stick")
	}
	if !strings.Contains(rsc, "timeout=5s") {
		t.Fatal("RADIUS timeout should be 5s")
	}
	if !strings.Contains(rsc, `filter remove [find comment="defconf"]`) {
		t.Fatal("should clear factory defconf firewall rules")
	}
	if !strings.Contains(rsc, `nat remove [find comment="defconf"]`) {
		t.Fatal("should clear factory defconf NAT rules")
	}
	// Guest SSID + mgmt OOB + AP-ready ports
	if !strings.Contains(rsc, "Syntropy-Guest") && !strings.Contains(rsc, "syntropy-guest") {
		t.Fatal("full bootstrap should configure open guest WiFi fallback")
	}
	if !strings.Contains(rsc, "bridge-syntropy-mgmt") {
		t.Fatal("management bridge required for lockout-safe OOB")
	}
	if !strings.Contains(rsc, "mgmt-dhcp") {
		t.Fatal("management DHCP required")
	}
	if strings.Contains(rsc, "allowed-interface-list=none") {
		t.Fatal("must not disable MAC-Winbox completely (lockout risk)")
	}
	// Customer/AP LAN ports on hotspot bridge
	if !strings.Contains(rsc, "interface=ether2 comment=syntropy-hs-port") {
		t.Fatal("ether2 should join hotspot bridge by default (AP uplink)")
	}
	// External portal auto-login needs http-pap; RADIUS uses http-chap
	if !strings.Contains(rsc, "login-by=http-chap,http-pap,cookie,mac-cookie") {
		t.Fatal("login-by must include http-chap and http-pap for Gate + RADIUS")
	}
	if !strings.Contains(rsc, "syntropy-tether-ttl1") || !strings.Contains(rsc, "new-ttl=set:1") {
		t.Fatal("bootstrap must set TTL=1 toward clients (blocks Personal Hotspot)")
	}
	if !strings.Contains(rsc, "syntropy-tether-ttl63") || !strings.Contains(rsc, "syntropy-tether-drop") {
		t.Fatal("bootstrap must emit TTL tethering drop (single-device)")
	}
	if !strings.Contains(rsc, "shared-users=1") {
		t.Fatal("hotspot user profile must set shared-users=1")
	}
	// Hotspot DNS static is mandatory for CNA / dns-name
	if !strings.Contains(rsc, "/ip dns static add name=") {
		t.Fatal("must add static DNS for hotspot dns-name")
	}
	if !strings.Contains(rsc, "dns-name=") {
		t.Fatal("hotspot profile must set dns-name")
	}
	if !strings.Contains(rsc, "dns-server="+strings.Split("10.10.0.1/24", "/")[0]) &&
		!strings.Contains(rsc, "dns-server=10.10.0.1") {
		t.Fatal("DHCP must point clients at hotspot gateway DNS")
	}
	if !strings.Contains(rsc, "authoritative=yes") {
		t.Fatal("DHCP server should be authoritative on customer LAN")
	}
	// Telemetry: source= must be a single-line string, not a { code block }
	if strings.Contains(rsc, "source={\n") || strings.Contains(rsc, "source={\r") {
		t.Fatal("telemetry source= must not use a multi-line { block }")
	}
	if !strings.Contains(rsc, `source=":local cpu`) {
		t.Fatal("telemetry source= must be a quoted single-line script string")
	}
	if !strings.Contains(rsc, `\$total`) || !strings.Contains(rsc, `\$cpu`) {
		t.Fatal("telemetry source string must escape $ as \\$ for RouterOS")
	}
	// wifi-qcom open SSID must set empty authentication-types
	if !strings.Contains(rsc, `syntropy-open-sec`) || !strings.Contains(rsc, `authentication-types=""`) {
		t.Fatal("modern wifi guest must use explicit open security profile")
	}
	if !strings.Contains(rsc, `security=syntropy-open-sec`) {
		t.Fatal("wifi configuration must reference open security profile")
	}
	if !strings.Contains(rsc, "GWN") && !strings.Contains(rsc, "Grandstream") && !strings.Contains(rsc, "AP") {
		// comments should mention AP topology
		if !strings.Contains(rsc, "AP") {
			t.Fatal("bootstrap should document external AP topology")
		}
	}
	if !strings.Contains(rsc, "/hotspot/") || !strings.Contains(rsc, "login.html") {
		t.Fatal("full bootstrap must install captive login.html redirect to Gate")
	}
	// RouterOS dollar trap: hex \24 + concat so Hotspot sees $(mac); flat :if not nested on-error
	if !strings.Contains(rsc, `:local dol "\24"`) && !strings.Contains(rsc, `:local dol "\\24"`) {
		// Generated Go string writes \24 into RSC as \24
		if !strings.Contains(rsc, `local dol`) {
			t.Fatal("login.html fallback must define :local dol to emit literal $")
		}
	}
	if !strings.Contains(rsc, `$dol . "(mac)`) {
		t.Fatal("login.html must concatenate $dol . \"(mac)...\" not raw $(mac) in double quotes")
	}
	if strings.Contains(rsc, "on-error={\n  :local dol") {
		t.Fatal("login.html fallback must not nest inside multi-line on-error (paste brace trap)")
	}
	if !strings.Contains(rsc, `:if ([:len [/file find name="hotspot/login.html"]] = 0) do={`) {
		t.Fatal("login.html fallback should use flat :if file-missing")
	}
	if strings.Contains(rsc, `contents="<!DOCTYPE`) && strings.Contains(rsc, `$(mac)`) {
		// Still allow fetch path; inline contents= must not embed raw $( in a double-quoted literal
		if strings.Contains(rsc, `contents="<!DOCTYPE html><html><head><meta charset=utf-8><meta http-equiv=refresh content=\"0;url=`) &&
			strings.Contains(rsc, `?mac=$(mac)`) {
			t.Fatal("must not put $(mac) inside a RouterOS double-quoted contents string")
		}
	}
	// No redundant per-interface WAN drop (WAN list covers ether1)
	if strings.Contains(rsc, "syntropy-drop-wan-if") {
		t.Fatal("redundant WAN interface drop should be removed; use in-interface-list=WAN only")
	}
	// Absolute path for interface list (no context switch)
	if strings.Contains(rsc, "/interface list\n:do { add name=WAN") {
		t.Fatal("use absolute /interface list add, not menu context switch")
	}

	// Must not mutate default hotspot profile
	if strings.Contains(rsc, "/ip hotspot profile set [find default]") ||
		strings.Contains(rsc, "/ip hotspot profile set [find name=default]") {
		t.Fatal("must not modify default hotspot profile")
	}
	// No redundant WG est rule
	if strings.Contains(rsc, "syntropy-input-wg-est") {
		t.Fatal("redundant WG established rule should be removed")
	}
	// No localhost walled garden
	if strings.Contains(rsc, "dst-host=localhost") {
		t.Fatal("localhost must not appear in walled garden")
	}
	// Portal FQDN present in walled garden
	if !strings.Contains(rsc, "dst-host=gate.syntropy.io comment=syntropy-gate") {
		t.Fatal("Gate portal FQDN must be in walled garden")
	}
	// Full mode enables management WiFi by default
	if !strings.Contains(rsc, `ssid="Syntropy-Mgmt"`) && !strings.Contains(rsc, "Syntropy-Mgmt") {
		t.Fatal("full bootstrap should enable management WiFi SSID")
	}
}

func TestRenderRSCWalledGardenIP(t *testing.T) {
	rsc := RenderRSC(BootstrapParams{
		NasIdentifier:  "syn-ip",
		PortalSlug:     "shop",
		Mode:           BootstrapModeFull,
		RadiusHost:     "169.58.144.247",
		RadiusSecret:   "secret",
		WGEndpoint:     "169.58.144.247:51820",
		WGAllowedIP:    "10.0.0.5/32",
		WGHubPublicKey: "HUBPUB",
		PortalHost:     "169.58.144.247",
		APIHost:        "169.58.144.247",
		IncludeSecrets: false,
	})
	// Raw IP must use walled-garden ip + dst-address, not dst-host
	if !strings.Contains(rsc, "/ip hotspot walled-garden ip add dst-address=169.58.144.247 comment=syntropy-gate") {
		t.Fatal("portal IP must use walled-garden ip dst-address")
	}
	if strings.Contains(rsc, "dst-host=169.58.144.247") {
		t.Fatal("raw IP must not use dst-host (Host header match)")
	}
}

func TestRenderRSCRadiusOverWGOptional(t *testing.T) {
	with := RenderRSC(BootstrapParams{
		NasIdentifier:    "syn-abc123",
		Mode:             BootstrapModeFull,
		RadiusHost:       "10.66.0.1",
		RadiusSrcAddress: "10.66.0.5",
		RadiusOverWG:     true,
		WGEndpoint:       "hub.syntropy.io:51820",
		WGAllowedIP:      "10.66.0.5/32",
		WGHubPublicKey:   "HUBPUB",
		PortalHost:       "gate.syntropy.io",
		APIHost:          "api.syntropy.io",
		IncludeSecrets:   false,
	})
	if !strings.Contains(with, "src-address=10.66.0.5") {
		t.Fatal("expected src-address when RadiusOverWG=true")
	}

	without := RenderRSC(BootstrapParams{
		NasIdentifier:  "syn-abc123",
		Mode:           BootstrapModeFull,
		RadiusHost:     "radius.public.example",
		RadiusOverWG:   false,
		WGEndpoint:     "hub.syntropy.io:51820",
		WGAllowedIP:    "10.66.0.5/32",
		WGHubPublicKey: "HUBPUB",
		PortalHost:     "gate.syntropy.io",
		APIHost:        "api.syntropy.io",
		IncludeSecrets: false,
	})
	// RADIUS client line ends with comment=syntropy — no src-address on that line
	if i := strings.Index(without, "accounting-port=1813 comment=syntropy"); i >= 0 {
		end := i + 90
		if end > len(without) {
			end = len(without)
		}
		snippet := without[i:end]
		if strings.Contains(snippet, "src-address=") {
			t.Fatalf("RADIUS client included src-address when RadiusOverWG=false: %s", snippet)
		}
	} else {
		t.Fatal("RADIUS client line not found")
	}
}

func TestRenderRSCVPNOnlyOmitsHotspot(t *testing.T) {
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
	if strings.Contains(rsc, "/ip hotspot walled-garden") {
		t.Fatal("vpn-only should not configure walled garden")
	}
	if strings.Contains(rsc, "/radius\n") || strings.Contains(rsc, "/radius add") {
		t.Fatal("vpn-only should not configure RADIUS client")
	}
	if strings.Contains(rsc, "name=hs-syntropy") {
		t.Fatal("vpn-only should not add hotspot server")
	}
	// VPN-only still installs firewall without place-before (empty-chain safe)
	if strings.Contains(rsc, "place-before=0") {
		t.Fatal("vpn-only must not use place-before=0 after emptying chains")
	}
	if !strings.Contains(rsc, "comment=syntropy-drop-invalid") {
		t.Fatal("vpn-only must still install baseline firewall rules")
	}
}

func TestRenderRSCOmitsSecretsWhenNotIncluded(t *testing.T) {
	rsc := RenderRSC(BootstrapParams{
		NasIdentifier:  "syn-abc123",
		Mode:           BootstrapModeFull,
		RadiusHost:     "radius.syntropy.io",
		RadiusSecret:   "org-radius-secret",
		RadiusOverWG:   false,
		WGEndpoint:     "hub.syntropy.io:51820",
		WGAllowedIP:    "10.66.0.5/32",
		WGHubPublicKey: "HUBPUB",
		PortalHost:     "gate.syntropy.io",
		APIHost:        "api.syntropy.io",
		IncludeSecrets: false,
	})
	if strings.Contains(rsc, "private-key=\"") {
		t.Fatal("should omit private-key when IncludeSecrets=false")
	}
	// RADIUS secret is org-scoped and always re-exported when provided
	if !strings.Contains(rsc, `secret="org-radius-secret"`) {
		t.Fatal("should include org radius secret even when WG private key is omitted")
	}
	if strings.Contains(rsc, "REPLACE_OR_ROTATE") || strings.Contains(rsc, "REPLACE_SET_ORG_RADIUS_SECRET") {
		t.Fatal("should not placeholder radius secret when RadiusSecret is set")
	}
}

func TestRenderRSCWarnsWithoutPortalFQDN(t *testing.T) {
	rsc := RenderRSC(BootstrapParams{
		NasIdentifier:  "syn-abc123",
		Mode:           BootstrapModeFull,
		RadiusHost:     "radius.syntropy.io",
		WGEndpoint:     "hub.syntropy.io:51820",
		WGAllowedIP:    "10.66.0.5/32",
		WGHubPublicKey: "HUBPUB",
		PortalHost:     "localhost",
		APIHost:        "api.syntropy.io",
		IncludeSecrets: false,
	})
	if !strings.Contains(rsc, "WARNING: no public Gate host") {
		t.Fatal("should warn when portal is localhost")
	}
	if strings.Contains(rsc, "dst-host=localhost") {
		t.Fatal("localhost must not be added to walled garden")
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

func TestCanonicalWalledGardenRejectsLocalhostAndPorts(t *testing.T) {
	list := CanonicalWalledGarden("https://gate.example.com:3000", "api.example.com")
	for _, h := range list {
		if strings.Contains(h.Host, ":") {
			t.Fatalf("host must not contain port: %s", h.Host)
		}
		if h.Host == "localhost" {
			t.Fatal("localhost must be filtered")
		}
	}
	found := false
	for _, h := range list {
		if h.Host == "gate.example.com" {
			found = true
		}
	}
	if !found {
		t.Fatal("portal host not present")
	}
}
