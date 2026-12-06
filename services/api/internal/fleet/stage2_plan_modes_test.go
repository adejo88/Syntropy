package fleet

import (
	"fmt"
	"strings"
	"testing"
)

func TestStage2PlanSkipsLoopbackAndConfiguresWifiPackage(t *testing.T) {
	spec := Stage2Spec{
		WANInterface: "ether1",
		MgmtPort:     "ether2",
		Services: []Stage2Service{{
			Mode:        ServiceModeHotspot,
			Enabled:     true,
			Interfaces:  []string{"ether3", "ether5", "ether7", "sfp1", "ether4", "ether6", "ether8", "lo", "wifi1"},
			GatewayCIDR: "10.20.0.1/24",
			PoolRanges:  "10.20.0.10-10.20.0.250",
			DNSName:     "login.hotspot",
		}},
		Wifi: &Stage2Wifi{Enabled: true, SSID: "DANJENRE WiFi", Iface: "wifi1"},
	}
	_, all := flattenPlan(Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "sekret", "syntropy-edge", "", ""))
	if strings.Contains(all, "interface=lo") {
		t.Fatalf("loopback must not be a bridge port:\n%s", all)
	}
	if !strings.Contains(all, "guest_plane /interface/bridge/port add") || !strings.Contains(all, "param interface=wifi1") {
		t.Fatalf("wifi1 should still join the guest bridge:\n%s", all)
	}
	if !strings.Contains(all, "wifi /interface/wifi/configuration add") || !strings.Contains(all, "param mode=ap") || !strings.Contains(all, "param ssid=DANJENRE WiFi") {
		t.Fatalf("L009 wifi package configuration missing:\n%s", all)
	}
	if strings.Contains(all, "wifi /interface/wifi set") && strings.Contains(all, "param ssid=") {
		// The configuration add carries ssid. A direct /interface/wifi set must
		// assign the profile, not an ssid parameter the wifi package rejects.
		for _, block := range strings.Split(all, "wifi /interface/wifi set") {
			if strings.Contains(block, "param ssid=") && !strings.Contains(block, "/interface/wifi/configuration") {
				t.Fatalf("direct wifi set must not pass ssid:\n%s", all)
			}
		}
	}
}

func TestStage2PlanHotspotRADIUSAndSharedUsers(t *testing.T) {
	spec := Stage2Spec{
		WANInterface: "ether1",
		Identity:     "syn-abc123abcde",
		Services: []Stage2Service{{
			Mode:        ServiceModeHotspot,
			Enabled:     true,
			Interfaces:  []string{"ether3", "ether4"},
			GatewayCIDR: "10.20.0.1/24",
			PoolRanges:  "10.20.0.10-10.20.0.250",
			DNSName:     "login.hotspot",
		}},
	}
	steps := Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "sekret", "syntropy-edge", "", "synadmin")
	ids, all := flattenPlan(steps)

	// Unbridge must happen before the guest plane is built (C2).
	if strings.Index(ids, "unbridge_ports") < 0 || strings.Index(ids, "unbridge_ports") > strings.Index(ids, "guest_plane") {
		t.Fatalf("C2: unbridge must precede guest_plane, got %s", ids)
	}
	if strings.Index(ids, "mgmt_scope") < strings.Index(ids, "firewall") {
		t.Fatal("H1: must not scope MAC-Winbox before firewall")
	}
	if !strings.HasSuffix(ids, "mgmt_scope") && !strings.Contains(ids, ",mgmt_scope") {
		t.Fatalf("H1: mgmt scoping missing: %s", ids)
	}
	if strings.Contains(all, "192.168.88.1") {
		t.Fatal("C3: must not move 192.168.88.1")
	}
	if strings.Contains(all, "disable_factory_admin") || (strings.Contains(all, "name=admin") && strings.Contains(all, "disabled=yes")) {
		t.Fatal("C4: must not disable factory admin in this plan")
	}
	if !strings.Contains(all, "param port="+CoAIncomingPort) {
		t.Fatalf("RADIUS incoming must be %s", CoAIncomingPort)
	}
	if strings.Contains(all, "param port=1700") {
		t.Fatal("do not pin 1700")
	}
	if !strings.Contains(all, "param shared-users="+HotspotProfileSharedUsers) {
		t.Fatal("hotspot user profile shared-users must be high so RADIUS Simultaneous-Use wins")
	}
	if !strings.Contains(all, "param radius-interim-update="+RadiusInterim) {
		t.Fatalf("interim must be %s", RadiusInterim)
	}
	if strings.Contains(all, "param rate-limit=") {
		t.Fatal("no per-router rate-limit — speeds come from the voucher via RADIUS")
	}
	if strings.Contains(all, "fasttrack") {
		t.Fatal("stage 2 must not add FastTrack rules")
	}
	if !strings.Contains(all, "param login-by=http-pap,cookie") {
		t.Fatal("default login-by is HTTP, not HTTPS")
	}
	if strings.Contains(all, "ssl-certificate") {
		t.Fatal("no certificate should be set by default")
	}
}

func TestStage2PlanDoesNotAutoClaimSparePorts(t *testing.T) {
	spec := Stage2Spec{WANInterface: "ether1", Services: []Stage2Service{{
		Mode: ServiceModeHotspot, Enabled: true,
		GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250",
		DNSName: "login.hotspot",
	}}}
	// Validation would reject empty ports; the plan itself must still not
	// invent ether3–8.
	steps := Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "s", "", "", "")
	for _, s := range steps {
		if s.ID == "unbridge_ports" {
			t.Fatal("must not auto-claim ether3–8 when the operator did not opt in")
		}
		for _, op := range s.Ops {
			if op.Params["interface"] == "ether3" || op.Params["interface"] == "sfp1" {
				t.Fatalf("unexpected auto-claimed port in %s: %+v", s.ID, op.Params)
			}
		}
	}
}

func TestStage2PlanIgnoresUntestedPPPoEAndIPoE(t *testing.T) {
	inv := []RouterInterface{
		{Name: "ether1", Type: "ether", Running: true, IsWANCandidate: true, Source: "enroll"},
		{Name: "ether2", Type: "ether", Running: true, Source: "enroll"},
		{Name: "ether3", Type: "ether", Running: true, Source: "enroll"},
		{Name: "ether4", Type: "ether", Running: true, Source: "enroll"},
	}
	spec := Stage2Spec{
		WANInterface: "ether1",
		Services: []Stage2Service{
			{Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"}, GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot"},
			{Mode: ServiceModePPPoE, Enabled: true, Beta: true, Interfaces: []string{"ether4"}, GatewayCIDR: "10.21.0.1/24", PoolRanges: "10.21.0.10-10.21.0.250", ServiceName: "syntropy", LocalAddress: "10.21.0.1"},
			{Mode: ServiceModeIPoE, Enabled: true, Beta: true, Interfaces: []string{"ether2"}, GatewayCIDR: "10.22.0.1/24", PoolRanges: "10.22.0.10-10.22.0.250"},
		},
	}
	issues := ValidateStage2Spec(spec, Stage2ValidateInput{Inventory: inv})
	if !issueCodes(issues)["service_not_available"] || !HasBlockingIssues(issues) {
		t.Fatalf("enabled PPPoE/IPoE must be a blocking service_not_available, got %v", issueCodes(issues))
	}
	steps := Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "sekret", "", "", "")
	ids, all := flattenPlan(steps)
	for _, forbid := range []string{"pppoe_plane", "pppoe_server", "ipoe_plane", "ipoe_server"} {
		if strings.Contains(ids, forbid) {
			t.Fatalf("plan must not contain %s: %s", forbid, ids)
		}
	}
	for _, forbid := range []string{"/interface/pppoe-server", "service=dhcp"} {
		if strings.Contains(all, forbid) {
			t.Fatalf("plan must not contain %q:\n%s", forbid, all)
		}
	}
}

func TestStage2PlanFirewallAndGuestRowsAreReplaced(t *testing.T) {
	spec := Stage2Spec{
		WANInterface: "ether1",
		PortalHost:   "https://portal.example.com",
		PortalSlug:   "demo-gate",
		Services: []Stage2Service{{
			Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"},
			BridgeName:  GuestHotspotBridge,
			GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250",
			DNSName: "login.hotspot", WalledGarden: []string{"pay.example.com"},
		}},
	}
	_, all := flattenPlan(Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "s", "", "", ""))
	for _, c := range []string{"syntropy-nat", "syntropy-fwd-est", "syntropy-fwd-hotspot", "syntropy-hs-gw"} {
		m := strings.Index(all, "match comment="+c+"\n")
		a := strings.Index(all, "param comment="+c+"\n")
		if m < 0 || a < 0 || m > a {
			t.Fatalf("%s must be removed before it is added (match=%d param=%d):\n%s", c, m, a, all)
		}
	}
	for _, want := range []string{"/radius ensure_coa_source", "match comment=syntropy-coa-in\n", "/ip/hotspot ensure_hotspot_html", "param base_url=https://portal.example.com", "param slug=demo-gate", "param dns-server=10.20.0.1", "/ip/dns set", "param allow-remote-requests=yes"} {
		if !strings.Contains(all, want) {
			t.Fatalf("plan missing %q:\n%s", want, all)
		}
	}
	m := strings.Index(all, "match name=syntropy-hs-pool\n")
	a := strings.Index(all, "param name=syntropy-hs-pool\n")
	if m < 0 || a < 0 || m > a {
		t.Fatalf("syntropy-hs-pool must be removed before it is added (match=%d param=%d)", m, a)
	}
	for _, want := range []string{"match comment=syntropy-wg-1\n", "match comment=syntropy-walled-1\n", "param comment=syntropy-walled-1\n"} {
		if !strings.Contains(all, want) {
			t.Fatalf("walled garden missing %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "param comment=syntropy-wg-1\n") {
		t.Fatal("walled garden rows must be added as syntropy-walled-<n>, not syntropy-wg-<n>")
	}
	if strings.Contains(all, "/interface/bridge remove_where") {
		t.Fatal("re-apply must not delete the guest bridge")
	}
}

func TestStage2PlanSkipsRadiusWhenNoServiceIsEnabled(t *testing.T) {
	spec := Stage2Spec{WANInterface: "ether1"}
	_, all := flattenPlan(Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "s", "", "", ""))
	if strings.Contains(all, "service=hotspot,ppp") {
		t.Fatalf("no enabled service must not add a hotspot,ppp RADIUS client:\n%s", all)
	}
}

func TestStaticWANDoesNotOverwriteDNS(t *testing.T) {
	spec := Stage2Spec{
		WANInterface: "ether1", WANType: WANTypeStatic,
		WANAddress: "203.0.113.10/30", WANGateway: "203.0.113.9", WANDNS: "1.1.1.1",
		Services: []Stage2Service{{Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"}, GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot"}},
	}
	_, all := flattenPlan(Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "s", "", "", ""))
	if strings.Contains(all, "wan /ip/dns ") {
		t.Fatalf("static WAN must not overwrite /ip/dns:\n%s", all)
	}
}

func TestWANChangeRequiresConfirmation(t *testing.T) {
	hs := Stage2Service{Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"}, GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot"}
	applied := Stage2Spec{WANInterface: "ether1", WANType: WANTypeDHCP, Services: []Stage2Service{hs}}
	next := applied
	next.WANType = WANTypePPPoE
	next.WANPPPoEUser = "isp"
	next.WANPPPoEPass = "pass"
	in := Stage2ValidateInput{Inventory: sampleInventory(), ProvisionStatus: ProvisionStatusReady, HasApplied: true, Applied: applied}
	if !issueCodes(ValidateStage2Spec(next, in))["wan_change_unconfirmed"] {
		t.Fatal("a WAN type change without confirmation must raise wan_change_unconfirmed")
	}
	in.ConfirmWANChange = true
	if issueCodes(ValidateStage2Spec(next, in))["wan_change_unconfirmed"] {
		t.Fatal("a confirmed WAN change must not raise wan_change_unconfirmed")
	}
}

func TestStage2PlanHTTPSRequiresCertificate(t *testing.T) {
	spec := Stage2Spec{
		WANInterface: "ether1",
		Services: []Stage2Service{{
			Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"},
			GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250",
			DNSName: "portal.example.com", HTTPS: true, Certificate: "le-portal",
		}},
	}
	_, all := flattenPlan(Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "s", "", "", ""))
	if !strings.Contains(all, "param login-by=https,http-pap,cookie") {
		t.Fatal("HTTPS login-by missing")
	}
	if !strings.Contains(all, "param ssl-certificate=le-portal") {
		t.Fatal("ssl-certificate missing")
	}
}

func TestStage2PlanWANStaticAndPPPoEClient(t *testing.T) {
	st := Stage2Spec{
		WANInterface: "ether1", WANType: WANTypeStatic,
		WANAddress: "192.0.2.10/24", WANGateway: "192.0.2.1", WANDNS: "1.1.1.1",
		Services: []Stage2Service{{Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"}, GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot"}},
	}
	_, all := flattenPlan(Stage2Plan(st, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "s", "", "", ""))
	if !strings.Contains(all, "param address=192.0.2.10/24") || !strings.Contains(all, "param gateway=192.0.2.1") {
		t.Fatal("static WAN ops missing")
	}

	pp := st
	pp.WANType = WANTypePPPoE
	pp.WANPPPoEUser = "isp-user"
	pp.WANPPPoEPass = "isp-pass"
	_, all = flattenPlan(Stage2Plan(pp, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "s", "", "", ""))
	if !strings.Contains(all, "param user=isp-user") {
		t.Fatal("pppoe client user missing")
	}
}

func flattenPlan(steps []Stage2Step) (ids, all string) {
	var idList []string
	var blob strings.Builder
	for _, s := range steps {
		idList = append(idList, s.ID)
		for _, op := range s.Ops {
			blob.WriteString(s.ID + " " + op.Menu + " " + op.Action + "\n")
			for k, v := range op.Match {
				blob.WriteString("  match " + k + "=" + v + "\n")
			}
			for k, v := range op.Params {
				blob.WriteString("  param " + k + "=" + v + "\n")
			}
		}
	}
	return strings.Join(idList, ","), blob.String()
}

// Voucher sessions must survive a sleeping phone and a dropped Wi-Fi link:
// mac-cookie re-logs the same phone in, keepalive never kicks a dozing
// phone, and the router takes the RADIUS Acct-Interim-Interval so the 150 s
// simultaneous-use window and acctsync CloseStale agree with the router.
// The hotspot profile's dns-name creates a dynamic /ip/dns/static row.
// RouterOS refuses to remove that row, so the static record has to be
// written after the profile is removed and before it is created again.
func TestStage2HotspotDNSInstalledBeforeProfile(t *testing.T) {
	step := planHotspotServer(Stage2Service{
		Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"},
		GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot",
	}, "", "https://portal.example.com", "demo-gate", "")
	profileRemove, dnsRemove, dnsAdd, profileAdd := -1, -1, -1, -1
	for i, op := range step.Ops {
		switch {
		case op.Menu == "/ip/hotspot/profile" && op.Action == OpActionRemoveWhere:
			profileRemove = i
		case op.Menu == "/ip/dns/static" && op.Action == OpActionRemoveWhere && op.Match["name"] == "login.hotspot":
			dnsRemove = i
		case op.Menu == "/ip/dns/static" && op.Action == OpActionAdd && op.Params["name"] == "login.hotspot":
			dnsAdd = i
			if op.Params["address"] != "10.20.0.1" || op.Params["comment"] != "syntropy-hotspot-dns" {
				t.Fatalf("dns static add params = %#v", op.Params)
			}
		case op.Menu == "/ip/hotspot/profile" && op.Action == OpActionAdd && op.Params["name"] == "syntropy-profile":
			profileAdd = i
		}
	}
	if profileRemove < 0 || dnsRemove < 0 || dnsAdd < 0 || profileAdd < 0 {
		t.Fatalf("missing ops profileRemove=%d dnsRemove=%d dnsAdd=%d profileAdd=%d", profileRemove, dnsRemove, dnsAdd, profileAdd)
	}
	if !(profileRemove < dnsRemove && dnsRemove < dnsAdd && dnsAdd < profileAdd) {
		t.Fatalf("dns static must follow profile removal and precede profile add: profileRemove=%d dnsRemove=%d dnsAdd=%d profileAdd=%d", profileRemove, dnsRemove, dnsAdd, profileAdd)
	}
}

func TestStage2HotspotUsesScriptWalledGarden(t *testing.T) {
	spec := Stage2Spec{
		WANInterface: "ether1",
		PortalHost:   "https://app.syntropy.com.ng",
		PortalSlug:   "demo-gate",
		APIHost:      "api.syntropy.com.ng",
		Services: []Stage2Service{{
			Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"},
			GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot",
		}},
	}
	var hotspot Stage2Step
	for _, step := range Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "s", "", "", "") {
		if step.ID == "hotspot" {
			hotspot = step
		}
	}
	if len(hotspot.Ops) == 0 || len(hotspot.Ops) > 200 {
		t.Fatalf("hotspot step has %d ops", len(hotspot.Ops))
	}
	httpHost := map[string]string{}
	httpsHost := map[string]bool{}
	for _, op := range hotspot.Ops {
		if op.Action != OpActionAdd {
			continue
		}
		switch op.Menu {
		case "/ip/hotspot/walled-garden":
			httpHost[op.Params["dst-host"]] = op.Params["comment"]
		case "/ip/hotspot/walled-garden/ip":
			if op.Params["dst-port"] == "443" && op.Params["protocol"] == "tcp" {
				httpsHost[op.Params["dst-host"]] = true
			}
		}
	}
	want := []struct{ host, comment string }{
		{"app.syntropy.com.ng", "syntropy-gate"},
		{"api.syntropy.com.ng", "syntropy-api"},
		{"paystack.com", "paystack"},
		{"*.paystack.com", "paystack"},
		{"*.paystack.co", "paystack"},
		{"checkout.paystack.com", "paystack"},
		{"api.paystack.co", "paystack"},
		{"js.paystack.co", "paystack"},
		{"*.monnify.com", "monnify"},
		{"sandbox.monnify.com", "monnify"},
		{"api.monnify.com", "monnify"},
		{"*.opaycheckout.com", "opay"},
		{"cashier.opaycheckout.com", "opay"},
		{"*.interswitchng.com", "interswitch"},
		{"*.flutterwave.com", "flutterwave"},
		{"*.remita.net", "remita"},
	}
	for _, w := range want {
		if httpHost[w.host] != w.comment {
			t.Errorf("http walled garden %s comment %q, want %q", w.host, httpHost[w.host], w.comment)
		}
	}
	for _, host := range []string{"app.syntropy.com.ng", "api.syntropy.com.ng", "paystack.com", "checkout.paystack.com", "api.paystack.co", "js.paystack.co", "sandbox.monnify.com", "api.monnify.com", "cashier.opaycheckout.com"} {
		if !httpsHost[host] {
			t.Errorf("exact host %s needs a tcp/443 ip walled-garden entry", host)
		}
	}
	if httpsHost["*.paystack.com"] || httpsHost["*.monnify.com"] {
		t.Fatal("wildcard hosts must stay on the HTTP list only")
	}
	for host := range httpHost {
		if strings.Contains(host, "apple.com") || strings.Contains(host, "gstatic.com") || strings.Contains(host, "msftconnecttest") {
			t.Fatalf("captive probe %s must not be allowlisted", host)
		}
	}
}

func TestStage2PlanInstallsNamedAdmin(t *testing.T) {
	spec := Stage2Spec{AdminUser: "synops-fa5e0c6f", AdminPass: "secret-value"}
	found := false
	for _, step := range Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "s", "", "", "") {
		if step.ID != "router_admin" {
			continue
		}
		found = true
		if len(step.Ops) != 1 || step.Ops[0].Action != OpActionEnsureNamedAdmin || step.Ops[0].Menu != "/user" {
			t.Fatalf("router_admin op = %#v", step.Ops)
		}
		if step.Ops[0].Params["name"] != "synops-fa5e0c6f" || step.Ops[0].Params["password"] != "secret-value" {
			t.Fatalf("params = %#v", step.Ops[0].Params)
		}
	}
	if !found {
		t.Fatal("plan with a stored named admin must install it")
	}
	spec.AdminPass = ""
	for _, step := range Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "s", "", "", "") {
		if step.ID == "router_admin" {
			t.Fatal("a plan without the stored password must not install the named admin")
		}
	}
}

func TestStage2PlanHotspotSessionProfiles(t *testing.T) {
	base := Stage2Service{
		Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"},
		GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot",
	}
	cases := []struct {
		name    string
		svc     func(Stage2Service) Stage2Service
		macAuth string
		loginBy string
	}{
		{"default", func(s Stage2Service) Stage2Service { return s }, "", "http-pap,cookie,mac-cookie"},
		{"mac auth", func(s Stage2Service) Stage2Service { return s }, "mac-secret", "http-pap,mac,cookie,mac-cookie"},
		{"https", func(s Stage2Service) Stage2Service { s.HTTPS, s.Certificate = true, "portal-cert"; return s }, "", "https,http-pap,cookie,mac-cookie"},
	}
	for _, c := range cases {
		step := planHotspotServer(c.svc(base), c.macAuth, "https://portal.example.com", "demo-gate", "")
		profile := lastProfileParams(step.Ops, "syntropy-profile")
		if profile["login-by"] != c.loginBy {
			t.Errorf("%s: login-by %q, want %q", c.name, profile["login-by"], c.loginBy)
		}
		if got := hotspotProfileParam(step.Ops, "radius-interim-update"); got != "received" {
			t.Errorf("%s: radius-interim-update %q, want received", c.name, got)
		}
		if got := hotspotProfileParam(step.Ops, "http-cookie-lifetime"); got != "1d" {
			t.Errorf("%s: http-cookie-lifetime %q, want 1d", c.name, got)
		}
		if got := hotspotProfileParam(step.Ops, "html-directory"); got != "hotspot" {
			t.Errorf("%s: html-directory %q, want hotspot", c.name, got)
		}
		if got := hotspotProfileParam(step.Ops, "html-directory-override"); got != HotspotHTMLDirectory {
			t.Errorf("%s: html-directory-override %q, want %q", c.name, got, HotspotHTMLDirectory)
		}
		server := opParams(step.Ops, "/ip/hotspot", "add", "hs-syntropy")
		if server["idle-timeout"] != "5m" || server["keepalive-timeout"] != "none" || server["disabled"] != "no" {
			t.Errorf("%s: hotspot server idle=%q keepalive=%q disabled=%q", c.name, server["idle-timeout"], server["keepalive-timeout"], server["disabled"])
		}
		for n := 1; n <= 10; n++ {
			name := "syntropy-" + itoaTest(n) + "dev"
			if opParams(step.Ops, "/ip/hotspot/user/profile", "add", name) == nil {
				t.Errorf("%s: %s is never created", c.name, name)
			}
			p := opParams(step.Ops, "/ip/hotspot/user/profile", "set", name)
			want := map[string]string{
				"shared-users": itoaTest(n), "keepalive-timeout": "none", "idle-timeout": "none",
				"status-autorefresh": "none", "transparent-proxy": "no",
				"add-mac-cookie": "yes", "mac-cookie-timeout": MacCookieTimeout,
			}
			for k, v := range want {
				if p[k] != v {
					t.Errorf("%s: %s %s=%q, want %q", c.name, name, k, p[k], v)
				}
			}
		}
		if got := opParams(step.Ops, "/ip/hotspot/user/profile", "set", "default")["shared-users"]; got != HotspotProfileSharedUsers {
			t.Errorf("%s: default shared-users %q", c.name, got)
		}
	}
	if MacCookieTimeout != "31d" {
		t.Fatalf("MacCookieTimeout %q", MacCookieTimeout)
	}
}

func TestValidateRejectsCaptiveProbeHostsInWalledGarden(t *testing.T) {
	for _, host := range []string{
		"captive.apple.com", "*.apple.com", "www.apple.com", "connectivitycheck.gstatic.com",
		"*.gstatic.com", "clients3.google.com", "www.msftconnecttest.com", "detectportal.firefox.com",
		"connectivitycheck.android.com", "CAPTIVE.APPLE.COM",
	} {
		spec := DefaultStage2Spec(Stage2DefaultsInput{NasIdentifier: "syn-x", Inventory: sampleInventory()})
		hs := spec.FirstService(ServiceModeHotspot)
		hs.Interfaces = []string{"ether3"}
		hs.WalledGarden = []string{"pay.example.com", host}
		issues := ValidateStage2Spec(spec, Stage2ValidateInput{Inventory: sampleInventory()})
		found := false
		for _, is := range issues {
			if is.Code == "walled_garden_probe" && is.Severity == "error" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: walled garden must refuse an OS captive probe host, got %+v", host, issues)
		}
	}
	spec := DefaultStage2Spec(Stage2DefaultsInput{NasIdentifier: "syn-x", Inventory: sampleInventory()})
	hs := spec.FirstService(ServiceModeHotspot)
	hs.Interfaces = []string{"ether3"}
	hs.WalledGarden = []string{"pay.example.com", "*.paystack.co", "apple.com.ng"}
	for _, is := range ValidateStage2Spec(spec, Stage2ValidateInput{Inventory: sampleInventory()}) {
		if is.Code == "walled_garden_probe" {
			t.Fatalf("payment hosts are fine: %+v", is)
		}
	}
}

func opParams(ops []ConfigOp, menu, action, name string) map[string]string {
	var out map[string]string
	for _, op := range ops {
		if op.Menu != menu || op.Action != action {
			continue
		}
		if op.Params["name"] == name || op.Match["name"] == name {
			out = op.Params
		}
	}
	return out
}

// lastProfileParams merges the add and later sets of one hotspot server profile.
func lastProfileParams(ops []ConfigOp, name string) map[string]string {
	out := map[string]string{}
	for _, op := range ops {
		if op.Menu != "/ip/hotspot/profile" || (op.Params["name"] != name && op.Match["name"] != name) {
			continue
		}
		for k, v := range op.Params {
			out[k] = v
		}
	}
	return out
}

func hotspotProfileParam(ops []ConfigOp, key string) string {
	return lastProfileParams(ops, "syntropy-profile")[key]
}

func itoaTest(n int) string { return fmt.Sprintf("%d", n) }
