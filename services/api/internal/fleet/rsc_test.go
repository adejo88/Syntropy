package fleet

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

var updateGolden = flag.Bool("update-golden", false, "rewrite golden bootstrap renders")

// fullModeParams is the production-shaped input the golden tests below render:
// every knob populated the way BootstrapRouter populates it.
func fullModeParams() BootstrapParams {
	return BootstrapParams{
		NasIdentifier:       "syn-abc123",
		PortalSlug:          "lab-gate",
		RouterID:            "550e8400-e29b-41d4-a716-446655440000",
		Mode:                BootstrapModeFull,
		RadiusHost:          "radius.syntropy.io",
		RadiusSecret:        "secret",
		RadiusSrcAddress:    "10.66.0.5",
		WGPrivateKey:        "PRIV",
		WGPublicKey:         "PUB",
		WGEndpoint:          "hub.syntropy.io:51820",
		WGAllowedIP:         "10.66.0.5/32",
		WGPeerAllowed:       "10.66.0.0/24",
		WGHubPublicKey:      "HUBPUB",
		PortalHost:          "gate.syntropy.io",
		APIHost:             "api.syntropy.io",
		PersistentKeepalive: 25,
		IncludeSecrets:      true,
		TelemetryURL:        "http://gate.syntropy.io/v1/edge/telemetry/tokentest",
		ROSAPIUser:          "syntropy-edge",
		ROSAPIPass:          "pass123456",
	}
}

func TestRenderRSCFullZeroTouch(t *testing.T) {
	rsc := RenderRSC(fullModeParams())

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
		"Syntropy bootstrap v10.1",
		"Full Captive Hotspot Mode",
		"/radius add service=hotspot,ppp address=\"radius.syntropy.io\"",
		"secret=\"secret\"",
		"/radius incoming set accept=yes port=3799",
		"/ip hotspot profile add name=syntropy-profile use-radius=yes",
		"login-by=http-pap,mac,cookie,mac-cookie",
		"/ip hotspot add name=hs-syntropy interface=bridge-syntropy-hs profile=syntropy-profile",
		"code=114 value=\"'https://gate.syntropy.io/v1/captive/lab-gate'\"",
		"comment=syntropy-capport",
		"dst-host=\"gate.syntropy.io\"",
		"dst-host=\"api.syntropy.io\"",
		"dst-host=\"paystack.com\"",
		"dst-host=\"*.monnify.com\"",
		"dst-host=\"*.opaycheckout.com\"",
		"syntropy-tether-ttl1",
		"syntropy-coa-in",
		"syntropy-drop-wan-new",
		"syntropy-drop-invalid",
		"dst-port=22,8291,8728,8729",
		"ng.pool.ntp.org",
		"name=syntropy-hotspot-html",
		"interval=6h",
		"hotspot/connect.html",
		"/ip dhcp-client",
		"address=10.10.0.1/24",
		"name=hs-pool",
		"name=hs-dhcp",
		"action=masquerade",
		"/interface list member add list=WAN",
		"/system ntp client servers remove [find where comment~\"syntropy\"]",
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
		"/import file-name=syntropy-bootstrap.rsc verbose=no",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("zero-touch command missing %q", want)
		}
	}
	// HP-01: public FQDN over HTTPS must fail closed — no check-certificate=no
	if strings.Contains(cmd, "check-certificate=no") {
		t.Fatal("cert validation must be on for public FQDN downloads")
	}
	if strings.Contains(cmd, "\n") {
		t.Fatal("zero-touch command must be a single line for reliable terminal paste")
	}
	// Lab hosts (raw IP) keep the legacy no-check behavior.
	lab := FetchImportCommand("https://102.92.22.55/v1/bootstrap/tok/rsc", "", "ether1", true)
	if !strings.Contains(lab, "check-certificate=no") {
		t.Fatal("raw-IP lab host must keep check-certificate=no")
	}
	if !strings.Contains(lab, "dst-path=syntropy-bootstrap.rsc") {
		t.Fatal("empty dstFile must default to syntropy-bootstrap.rsc")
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

	// HP-13: side-channel management planes locked down; OOB fallback intact
	for _, want := range []string{
		"/ip ssh set strong-crypto=yes",
		"/tool mac-server set allowed-interface-list=none",
		"/tool mac-server mac-winbox set allowed-interface-list=none",
		"/ip neighbor discovery-settings set discover-interface-list=none",
		"/tool bandwidth-server set enabled=no",
		"/ip cloud set ddns-enabled=auto update-time=no",
		"protocol=icmpv6 comment=syntropy-v6-icmp",
		"src-address=fe80::/10 comment=syntropy-v6-ll-mgmt",
		"chain=input action=drop comment=syntropy-v6-input-drop",
		"chain=forward action=drop comment=syntropy-v6-fwd-drop",
		"src-address=192.168.88.0/24 comment=syntropy-mgmt-local",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("hardening missing %q", want)
		}
	}
	if strings.Contains(rsc, "/ipv6 settings set disable-ipv6") {
		t.Error("IPv6 must be firewalled, not disabled — disabling kills link-local management mid-import (device-verified 2026-10-04)")
	}
	if strings.Contains(rsc, "list=SYNTROPY-MGMT") {
		t.Fatal("SYNTROPY-MGMT list is referenced by no rule — stop building it (audit L1)")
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
	// HP-07: vpn_only gets the base firewall, service hardening, and NTP
	for _, want := range []string{
		"comment=syntropy-input-final-drop",
		"comment=syntropy-drop-wan-new",
		"/ip service set telnet disabled=yes",
		"/system ntp client set enabled=yes",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("vpn-only missing base hardening %q", want)
		}
	}
	if strings.Contains(rsc, "comment=syntropy-fwd-block-guest-wg") {
		t.Fatal("vpn-only must not emit hotspot-bridge-scoped rules (bridge absent)")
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

func TestRenderRSCHardeningBaseline(t *testing.T) {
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

	// HP-04: version guard and pre-change export must precede the first change
	guard := strings.Index(rsc, `:error "SYNTROPY: requires RouterOS 7.x"`)
	snapshot := strings.Index(rsc, "/export compact file=pre-syntropy")
	firstChange := strings.Index(rsc, "/ip dns set servers=")
	if guard < 0 || snapshot < 0 || firstChange < 0 || guard > firstChange || snapshot > firstChange {
		t.Fatal("version guard and pre-change export must run before any configuration change")
	}
	if !strings.Contains(rsc, "Syntropy bootstrap v10.1") {
		t.Fatal("bootstrap version marker must be v10.1")
	}

	// HP-02: terminal input drop is the last input rule — guests cannot reach SSH/Winbox/API
	finalDrop := strings.Index(rsc, "comment=syntropy-input-final-drop")
	lanIcmp := strings.Index(rsc, "comment=syntropy-lan-icmp")
	wanNew := strings.Index(rsc, "comment=syntropy-drop-wan-new")
	mgmtLocal := strings.Index(rsc, "comment=syntropy-mgmt-local")
	if finalDrop < 0 || lanIcmp < 0 || wanNew < 0 || mgmtLocal < 0 ||
		finalDrop < lanIcmp || finalDrop < wanNew || finalDrop < mgmtLocal {
		t.Fatal("final input drop must come after every input accept rule")
	}

	// OOB mgmt bridge keeps DHCP/DNS/ICMP so the 192.168.88.x fallback survives the final drop
	for _, want := range []string{
		"dst-port=67 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dhcp",
		"dst-port=53 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dns-udp",
		"dst-port=53 in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-dns-tcp",
		"protocol=icmp in-interface=bridge-syntropy-mgmt comment=syntropy-mgmt-icmp",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("missing OOB mgmt accept rule: %q", want)
		}
	}

	// HP-03: hotspot guests must not route into the WireGuard management plane
	fwdBlock := strings.Index(rsc, "comment=syntropy-fwd-block-guest-wg")
	fwdEst := strings.Index(rsc, "comment=syntropy-fwd-est")
	if fwdBlock < 0 || fwdEst < 0 || fwdBlock < fwdEst {
		t.Fatal("guest→WG forward block missing or misordered")
	}
	if !strings.Contains(rsc, "chain=forward action=drop in-interface=bridge-syntropy-hs out-interface=wg-syntropy comment=syntropy-fwd-block-guest-wg") {
		t.Fatal("forward block must be scoped to the hotspot bridge and wg-syntropy")
	}

	// RB-07: WAN bogon drops precede the established/related accepts so a
	// spoofed source cannot ride an established-state pass.
	bogon := strings.Index(rsc, "comment=syntropy-drop-wan-fwd-bogon")
	fwdEst2 := strings.Index(rsc, "comment=syntropy-fwd-est")
	if bogon < 0 || fwdEst2 < 0 || bogon > fwdEst2 {
		t.Fatal("WAN bogon forward drop must precede the established/related accept")
	}
	// RB-07: MikroTik checklist remainder present.
	for _, want := range []string{
		"/tool romon set enabled=no",
		"/ip proxy set enabled=no",
		"/ip socks set enabled=no",
		"/ip upnp set enabled=no",
		"/ip settings set tcp-syncookies=yes",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("RB-07 hardening missing %q", want)
		}
	}
	// RB-09: guest hygiene rules present and scoped to the hotspot bridge.
	for _, want := range []string{
		"chain=forward action=drop protocol=tcp dst-port=25 in-interface=bridge-syntropy-hs out-interface-list=WAN comment=syntropy-block-smtp",
		"chain=input action=drop protocol=udp src-port=67 in-interface=bridge-syntropy-hs comment=syntropy-drop-rogue-dhcp",
		"tls-host=cloudflare-dns.com comment=syntropy-block-doh",
		"tls-host=use-application-dns.net comment=syntropy-block-doh",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("RB-09 guest hygiene missing %q", want)
		}
	}
	// RB-15: profile interim matches the RADIUS attribute (60s).
	if !strings.Contains(rsc, "radius-interim-update=1m") {
		t.Error("hotspot profile interim must be 1m to match Acct-Interim-Interval=60")
	}
	// RB-17: debug footer checks the tunnel first, and never the fragile index.
	if strings.Contains(rsc, "/radius monitor 0") {
		t.Error("footer must not use positional /radius monitor 0")
	}
	for _, want := range []string{
		"/interface wireguard peers print",
		"/radius monitor [find comment=\"syntropy-radius\"]",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("footer debug line missing %q", want)
		}
	}
}

// RB-03: when the hub tunnel IP is provided the CoA accept is pinned to it.
func TestRenderRSCPinsCoAWhenHubAddressGiven(t *testing.T) {
	p := fullModeParams()
	p.WGHubAddress = "10.66.0.1"
	rsc := RenderRSC(p)
	if !strings.Contains(rsc, "dst-port=3799 in-interface=wg-syntropy src-address=10.66.0.1 comment=syntropy-coa-in") {
		t.Fatal("CoA accept must be pinned to the hub tunnel address when provided")
	}
	p2 := fullModeParams()
	rsc2 := RenderRSC(p2)
	if strings.Contains(rsc2, "dst-port=3799 in-interface=wg-syntropy src-address=") {
		t.Fatal("CoA accept must stay interface-only when no hub address is provided")
	}
}

// RB-05: the OOB subnet exists on one L3 interface only.
func TestRenderRSCMgmtSubnetSingleInterface(t *testing.T) {
	rsc := RenderRSC(fullModeParams())
	if n := strings.Count(rsc, "address=192.168.88.1/24"); n != 1 {
		t.Fatalf("192.168.88.1/24 appears %d times, want exactly 1 (mgmt bridge only)", n)
	}
	if strings.Contains(rsc, "syntropy-mgmt-oob-factory") {
		t.Fatal("factory-bridge duplicate OOB address must be gone (RB-05)")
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

func TestValidateBootstrapParams(t *testing.T) {
	base := BootstrapParams{NasIdentifier: "syn-abc123"}
	if err := ValidateBootstrapParams(base); err != nil {
		t.Fatalf("clean params rejected: %v", err)
	}
	bad := base
	bad.NasIdentifier = `syn"); /user add name=hacker`
	if err := ValidateBootstrapParams(bad); err == nil {
		t.Fatal("script injection in NasIdentifier must be rejected")
	}
	bad = base
	bad.RadiusHost = "radius host with spaces"
	if err := ValidateBootstrapParams(bad); err == nil {
		t.Fatal("invalid RADIUS host must be rejected")
	}
	// The local compose stack names the server "radius"; a bare label resolves
	// on the container network, so it must render, not 400 the whole bootstrap.
	for _, h := range []string{"radius", "10.0.0.9", "radius.local", "radius.syntropy.io"} {
		bad = base
		bad.RadiusHost = h
		if err := ValidateBootstrapParams(bad); err != nil {
			t.Fatalf("RADIUS host %q rejected: %v", h, err)
		}
	}
	bad = base
	bad.RadiusHost = `radius"; /user add name=hacker`
	if err := ValidateBootstrapParams(bad); err == nil {
		t.Fatal("script injection in RadiusHost must be rejected")
	}
	bad = base
	bad.HSGatewayCIDR = "10.10.0.1/24"
	if err := ValidateBootstrapParams(bad); err != nil {
		t.Fatalf("valid CIDR rejected: %v", err)
	}
	bad.HSGatewayCIDR = "10.10.0.1"
	if err := ValidateBootstrapParams(bad); err == nil {
		t.Fatal("bare IP as CIDR must be rejected")
	}
	bad = base
	bad.ExtraWalledGarden = []string{"example.com", "not a host!"}
	if err := ValidateBootstrapParams(bad); err == nil {
		t.Fatal("invalid walled-garden entry must be rejected")
	}
}

// MT-03 / M8: the validator must cover EVERY string knob RenderRSC
// interpolates, not the subset the first call site happened to mention.
// Reflection makes a newly added field fail until it is bounded.
func TestValidateBootstrapParamsRejectsMetacharactersInEveryField(t *testing.T) {
	valid := BootstrapParams{
		NasIdentifier: "syn-abc123", PortalSlug: "lab-gate",
		RouterID: "550e8400-e29b-41d4-a716-446655440000",
		Mode:     BootstrapModeFull,
	}
	if err := ValidateBootstrapParams(valid); err != nil {
		t.Fatalf("baseline rejected: %v", err)
	}
	rv := reflect.ValueOf(valid)
	rt := rv.Type()
	hostile := `wifi1" ; /user add name=pwned`
	checked := 0
	for i := 0; i < rt.NumField(); i++ {
		f := rt.Field(i)
		if f.Type.Kind() != reflect.String || f.Type != reflect.TypeOf("") {
			continue // BootstrapMode and friends are enum-checked, not interpolated
		}
		if f.Name == "Mode" {
			continue
		}
		next := rv
		nv := reflect.New(rt).Elem()
		nv.Set(next)
		nv.Field(i).SetString(hostile)
		if err := ValidateBootstrapParams(nv.Interface().(BootstrapParams)); err == nil {
			t.Errorf("%s: hostile value accepted", f.Name)
		}
		checked++
	}
	if checked < 25 {
		t.Fatalf("only %d string fields covered — the loop is not walking BootstrapParams", checked)
	}
}

// MT-01 / M8: with the radio disabled the script must not mention Wi-Fi
// configuration at all. A count assertion (not "contains") is required because
// a duplicated block was previously indistinguishable from an idempotent one.
func TestRenderRSCWifiDisabledEmitsNoRadioConfig(t *testing.T) {
	p := fullModeParams()
	p.WifiEnabled = false
	p.GuestSSID = "Syntropy WIFI"
	rsc := RenderRSC(p)
	for _, banned := range []string{
		"syntropy-guest-open",
		"syntropy-guest-cfg",
		"syntropy-open-sec",
		"interface wireless set",
		"interface wifi set",
		"interface wifi security",
		"interface wifi configuration",
	} {
		if n := strings.Count(rsc, banned); n != 0 {
			t.Errorf("WifiEnabled=false: %q appears %d times, want 0", banned, n)
		}
	}
	if !strings.Contains(rsc, "Wi-Fi radio left untouched") {
		t.Error("disabled path should state that the radio was left alone")
	}
}

func TestRenderRSCWifiEnabledEmitsRadioOnce(t *testing.T) {
	p := fullModeParams()
	p.WifiEnabled = true
	p.WifiIface = "wlan1"
	p.GuestSSID = "Syntropy WIFI"
	rsc := RenderRSC(p)
	// legacy + wifiwave2 paths both exist, but no command may be duplicated
	for _, want := range []struct {
		token string
		count int
	}{
		{"security-profiles add name=syntropy-guest-open", 1},
		{"configuration add name=syntropy-guest-cfg", 1},
		{"/ip hotspot user profile add name=syntropy-5dev", 1},
		{"bridge=bridge-syntropy-hs interface=wlan1 comment=syntropy-hs-port", 1},
	} {
		if n := strings.Count(rsc, want.token); n != want.count {
			t.Errorf("%q appears %d times, want %d", want.token, n, want.count)
		}
	}
	// RB-10: the regex over every wifi* radio is gone, and radios the caller
	// did not name are never bridged into the hotspot.
	if strings.Contains(rsc, "find name~") {
		t.Error("radio selection must not use a name-prefix regex (MT-02/RB-10)")
	}
	for _, stray := range []string{"interface=wifi1", "interface=wifi2"} {
		if strings.Contains(rsc, stray) {
			t.Errorf("unrequested radio %q must never be touched (RB-10)", stray)
		}
	}
}

// RB-02/13: the telemetry script policy grants ftp (fetch needs it) and the
// payload carries cpu+mem+disk plus RouterOS identity, on the shared body.
func TestRenderRSCTelemetryScriptPolicyAndPayload(t *testing.T) {
	rsc := RenderRSC(fullModeParams())
	if !strings.Contains(rsc, "name=syntropy-telemetry owner=admin policy=read,write,test,policy,ftp") {
		t.Fatal("telemetry script must grant the ftp policy or /tool fetch fails silently (RB-02)")
	}
	for _, want := range []string{"&disk=", "&ver=", "&board=", "&fw="} {
		if !strings.Contains(rsc, want) {
			t.Errorf("telemetry payload missing %q (RB-13)", want)
		}
	}
}

// RB-01: one cert-validation decision across emitters — public FQDN fails
// closed, raw-IP/localhost and the lab flag keep the legacy no-check.
func TestFetchCertCheckSingleDecision(t *testing.T) {
	cases := []struct {
		url      string
		insecure bool
		want     string
	}{
		{"https://gate.syntropy.io/x", false, ""},
		{"https://102.92.22.55/x", false, " check-certificate=no"},
		{"https://localhost/x", false, " check-certificate=no"},
		{"https://gate.syntropy.io/x", true, " check-certificate=no"},
		{"http://gate.syntropy.io/x", false, ""},
	}
	for _, c := range cases {
		if got := fetchCertCheck(c.url, c.insecure); got != c.want {
			t.Errorf("fetchCertCheck(%q,%v)=%q want %q", c.url, c.insecure, got, c.want)
		}
	}
	// The unescaped on-event twin must not carry script-source escaping.
	raw := telemetryOnEventSource("https://gate/x", "")
	if strings.Contains(raw, `\$`) || strings.Contains(raw, `\"`) {
		t.Fatal("on-event source must be raw RouterOS, not script-source escaped")
	}
	if !strings.Contains(raw, "free-hdd-space") {
		t.Fatal("on-event source must carry the shared payload")
	}
}

// RB-08: the named admin credential renders only when both halves are set.
func TestRenderRSCAdminUserSection(t *testing.T) {
	p := fullModeParams()
	rsc := RenderRSC(p)
	if strings.Contains(rsc, "name=syntropy-admin policy=") {
		t.Fatal("admin group must not render without the credential")
	}
	p.AdminUser = "synops-abcd1234"
	p.AdminPass = "secret-value-123"
	rsc = RenderRSC(p)
	for _, want := range []string{
		`/user add name=synops-abcd1234 password="secret-value-123" group=full comment=syntropy-admin`,
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("RB-08 admin section missing %q", want)
		}
	}
	if strings.Contains(rsc, "name=admin] disabled=yes") {
		t.Fatal("bootstrap must NEVER disable the factory admin (RB-08 is pack-only)")
	}
}

// RB-07: remote syslog renders only when a sink is configured and a tunnel IP
// exists; the target is the hub tunnel address with the router tunnel source.
func TestRenderRSCRemoteSyslogGated(t *testing.T) {
	p := fullModeParams()
	rsc := RenderRSC(p)
	if strings.Contains(rsc, "syntropy-syslog") {
		t.Fatal("syslog must not render without SyslogHost")
	}
	p.SyslogHost = "10.66.0.1"
	rsc = RenderRSC(p)
	for _, want := range []string{
		"/system logging action add name=syntropy-syslog target=remote remote=10.66.0.1:514 src-address=10.66.0.5",
		"/system logging add topics=info,warning,error action=syntropy-syslog",
	} {
		if !strings.Contains(rsc, want) {
			t.Errorf("RB-07 syslog missing %q", want)
		}
	}
}

// RB-11: no unscoped destructive removes remain.
func TestRenderRSCNoUnscopedRemoves(t *testing.T) {
	rsc := RenderRSC(fullModeParams())
	if strings.Contains(rsc, "/ip hotspot remove [find]") {
		t.Error("hotspot remove must be comment/name scoped (MT-05)")
	}
	if strings.Contains(rsc, "/ip dhcp-server remove [find interface=bridge]") {
		t.Error("factory-bridge DHCP removal must be gone (MT-05)")
	}
	if strings.Contains(rsc, "/system ntp client servers remove [find]") {
		t.Error("NTP server removal must be comment-scoped (MT-05)")
	}
}

// RB-18: the zero-touch command imports only after the file actually landed.
func TestFetchImportCommandsImportGuard(t *testing.T) {
	cmd := FetchImportCommand("https://gate.syntropy.io/v1/bootstrap/tok/rsc", "syntropy-bootstrap.rsc", "ether1", true)
	if !strings.Contains(cmd, `/file find where name~"syntropy-bootstrap.rsc"`) {
		t.Fatal("import must be guarded on the downloaded file existing (RB-18)")
	}
	if !strings.Contains(cmd, "no file downloaded") {
		t.Fatal("failed download must end in the one honest error")
	}
}

// MT-04 / M8: radiuswriter names a Mikrotik-Group profile per tier. Every name
// it can ever emit must exist as a hotspot user profile in the bootstrap, or
// the router silently falls back to `default` (shared-users=unlimited).
func TestBootstrapProfilesCoverEveryRADIUSGroup(t *testing.T) {
	rsc := RenderRSC(fullModeParams())
	tiers := map[int]bool{}
	for n := 0; n <= 12; n++ {
		for _, kv := range radiuswriter.BuildAccessReplyAttrs(radiuswriter.AccessPolicy{
			DurationSec: 3600, RateLimit: "5M/5M", SharedUsers: n,
		}) {
			if kv[0] != "Mikrotik-Group" {
				continue
			}
			tier, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(kv[1], "syntropy-"), "dev"))
			if err != nil {
				t.Fatalf("radiuswriter tier %d names unparseable group %q", n, kv[1])
			}
			tiers[tier] = true
		}
	}
	if len(tiers) < 10 {
		t.Fatalf("expected radiuswriter to emit tiers 1..10, got %d", len(tiers))
	}
	for n := range tiers {
		token := fmt.Sprintf("hotspot user profile add name=syntropy-%ddev shared-users=%d ", n, n)
		if !strings.Contains(rsc, token) {
			t.Errorf("bootstrap never creates hotspot profile for tier %d (%s)", n, token)
		}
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

// RB-16: golden renders per combination. Every token change — a new rule, a
// duplicated block, a dropped hardening line — fails the diff until the golden
// is explicitly regenerated, so the emit surface cannot drift silently.
func TestRenderRSCGoldenFiles(t *testing.T) {
	vpn := func() BootstrapParams {
		p := fullModeParams()
		p.Mode = BootstrapModeVPNOnly
		p.TelemetryURL = ""
		p.ROSAPIUser = ""
		p.ROSAPIPass = ""
		return p
	}
	combos := []struct {
		name string
		p    BootstrapParams
	}{
		{"full-default", fullModeParams()},
		{"full-wifi", func() BootstrapParams {
			p := fullModeParams()
			p.WifiEnabled = true
			p.WifiIface = "wlan1"
			p.GuestSSID = "Syntropy WIFI"
			return p
		}()},
		{"full-antishare", func() BootstrapParams { p := fullModeParams(); p.AntiSharing = true; return p }()},
		{"full-macauth", func() BootstrapParams { p := fullModeParams(); p.MacAuthPassword = "mac-auth-secret-1"; return p }()},
		{"vpn-default", vpn()},
		{"vpn-antishare", func() BootstrapParams { p := vpn(); p.AntiSharing = true; return p }()},
	}
	for _, c := range combos {
		c := c
		t.Run(c.name, func(t *testing.T) {
			got := normalizeGolden(RenderRSC(c.p))
			path := filepath.Join("testdata", "golden", c.name+".rsc")
			if *updateGolden {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("golden missing — regenerate with: go test ./internal/fleet -run TestRenderRSCGoldenFiles -update-golden: %v", err)
			}
			if got != string(want) {
				g, w := []rune(got), []rune(string(want))
				i := 0
				for i < len(g) && i < len(w) && g[i] == w[i] {
					i++
				}
				lo := i - 80
				if lo < 0 {
					lo = 0
				}
				hi := i + 80
				if hi > len(g) {
					hi = len(g)
				}
				t.Fatalf("golden %s drifted at offset %d\ncontext: %q", c.name, i, string(g[lo:hi]))
			}
		})
	}
}

// generated-at is the only wall-clock token in the render; normalize it so
// goldens are deterministic.
func normalizeGolden(rsc string) string {
	return regexp.MustCompile(`generated-at=[^\n]*`).ReplaceAllString(rsc, "generated-at=NORMALIZED")
}
