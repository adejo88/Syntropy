package fleet

import (
	"strings"
	"testing"
)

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

func TestStage2PlanPPPoEAndIPoEGeneration(t *testing.T) {
	spec := Stage2Spec{
		WANInterface: "ether1",
		Services: []Stage2Service{
			{Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"}, GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot"},
			{Mode: ServiceModePPPoE, Enabled: true, Beta: true, Interfaces: []string{"ether4"}, GatewayCIDR: "10.21.0.1/24", PoolRanges: "10.21.0.10-10.21.0.250", ServiceName: "syntropy", LocalAddress: "10.21.0.1"},
			{Mode: ServiceModeIPoE, Enabled: true, Beta: true, Interfaces: []string{"ether2"}, GatewayCIDR: "10.22.0.1/24", PoolRanges: "10.22.0.10-10.22.0.250"},
		},
	}
	steps := Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "sekret", "", "", "")
	ids, all := flattenPlan(steps)
	for _, want := range []string{"pppoe_plane", "pppoe_server", "ipoe_plane", "ipoe_server", "hotspot", "radius", "guest_plane"} {
		if !strings.Contains(ids, want) {
			t.Fatalf("missing step %s in %s", want, ids)
		}
	}
	for _, s := range steps {
		if s.ID == "pppoe_server" || s.ID == "ipoe_server" || s.ID == "pppoe_plane" || s.ID == "ipoe_plane" {
			if !s.Beta {
				t.Fatalf("%s should be labelled beta", s.ID)
			}
		}
	}
	if !strings.Contains(all, "param service=hotspot,ppp,dhcp") && !strings.Contains(all, "param service=hotspot,ppp") {
		// service order is hasHS, hasPPP, hasIPOE -> hotspot,ppp,dhcp
		if !strings.Contains(all, "hotspot,ppp,dhcp") {
			t.Fatalf("RADIUS services should include hotspot, ppp and dhcp:\n%s", all)
		}
	}
	if !strings.Contains(all, "param use-radius=yes") {
		t.Fatal("PPPoE and IPoE must use RADIUS")
	}
	if strings.Contains(all, "param rate-limit=") {
		t.Fatal("PPPoE/IPoE must not set a profile rate-limit")
	}
	if !strings.Contains(all, "param only-one=no") {
		t.Fatal("PPPoE only-one=no so RADIUS Simultaneous-Use wins")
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
