package fleet

import (
	"strings"
	"testing"
)

func TestStage2PlanFixesAuditFindings(t *testing.T) {
	spec := Stage2Spec{
		WANInterface:    "ether1",
		CompleteSiteKit: true,
		BridgePorts:     []string{"ether3", "ether4"},
		HotspotDNSName:  "hotspot.lan",
		NasIdentifier:   "syn-abc123abcde",
	}
	steps := Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "sekret", "syntropy-edge", "", "synadmin")
	ids := make([]string, 0, len(steps))
	var blob strings.Builder
	for _, s := range steps {
		ids = append(ids, s.ID)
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
	joined := strings.Join(ids, ",")
	if !strings.HasPrefix(joined, "unbridge_ports,") {
		t.Fatalf("C2: first step must detach factory bridge ports, got %s", joined)
	}
	if !strings.Contains(joined, ",mgmt_scope") {
		t.Fatalf("H1: mgmt scoping must be last-ish, got %s", joined)
	}
	if strings.Index(joined, "mgmt_scope") < strings.Index(joined, "firewall") {
		t.Fatal("H1: must not scope MAC-Winbox before firewall/services")
	}
	all := blob.String()
	if !strings.Contains(all, "match interface=ether3") || !strings.Contains(all, "/interface/bridge/port") {
		t.Fatal("C2: must remove ether3 from the factory bridge before re-adding")
	}
	if strings.Contains(all, "192.168.88.1") {
		t.Fatal("C3: stage 2 must not add or move 192.168.88.1 in this pass")
	}
	if strings.Contains(all, "disable_factory_admin") || strings.Contains(all, "name=admin") && strings.Contains(all, "disabled=yes") {
		t.Fatal("C4: factory admin disable is a separate verified push, not a mid-plan op")
	}
	if !strings.Contains(all, "param port="+CoAIncomingPort) {
		t.Fatalf("RADIUS incoming must be %s to match the CoA sender", CoAIncomingPort)
	}
	if strings.Contains(all, "param port=1700") {
		t.Fatal("do not pin official default 1700 — this fleet sends CoA to 3799")
	}
}

func TestStage2PlanDoesNotAutoClaimSparePorts(t *testing.T) {
	spec := Stage2Spec{WANInterface: "ether1"} // no complete_site_kit, no ports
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

func TestConfirmStage1ResultBody(t *testing.T) {
	if got := (ConfirmStage1Result{Status: "ok"}).Body(); got != "status=ok\n" {
		t.Fatalf("ok body %q", got)
	}
	if got := (ConfirmStage1Result{Status: "wait", Reason: "no handshake yet"}).Body(); !strings.Contains(got, "status=wait") {
		t.Fatalf("wait body %q", got)
	}
}

func TestProvisionStatusConstants(t *testing.T) {
	for _, s := range []string{
		ProvisionStatusPendingPaste, ProvisionStatusConnected,
		ProvisionStatusConfiguring, ProvisionStatusReady, ProvisionStatusFailed,
	} {
		if s == "" {
			t.Fatal("empty status constant")
		}
	}
}
