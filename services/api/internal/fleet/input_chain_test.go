package fleet

import (
	"net"
	"strings"
	"testing"
)

// --- plan validation --------------------------------------------------------

func TestValidateInputChainPlanRejectsUnsafeDrop(t *testing.T) {
	filter := "/ip/firewall/filter"
	wgListen := addOp(filter, map[string]string{"chain": "input", "action": "accept", "protocol": "udp", "dst-port": "13231", "comment": "syntropy-wg-listen"})
	// The 2026-12-02 failure: guest accepts then a bare terminal drop.
	if err := ValidateInputChainPlan([]ConfigOp{wgListen, terminalInputDropOp()}); err == nil || !strings.Contains(err.Error(), "established") {
		t.Fatalf("drop without established accept must be refused, got %v", err)
	}
	est := addOp(filter, map[string]string{"chain": "input", "action": "accept", "connection-state": "established,related,untracked", "comment": commentInputEst})
	if err := ValidateInputChainPlan([]ConfigOp{est, terminalInputDropOp()}); err == nil || !strings.Contains(err.Error(), "8728") {
		t.Fatalf("drop without tunnel API accept must be refused, got %v", err)
	}
	optEst := est
	optEst.Optional = true
	if err := ValidateInputChainPlan(append([]ConfigOp{optEst}, append(inputMgmtAcceptOps()[8:9:9], terminalInputDropOp())...)); err == nil {
		t.Fatal("an optional established accept may fail silently; it must not satisfy the guard")
	}
	ok := append(inputMgmtAcceptOps(), terminalInputDropOp())
	if err := ValidateInputChainPlan(ok); err != nil {
		t.Fatalf("safe plan refused: %v", err)
	}
	late := append(append([]ConfigOp{}, ok...), addOp(filter, map[string]string{"chain": "input", "action": "accept", "protocol": "udp", "dst-port": "3799"}))
	if err := ValidateInputChainPlan(late); err == nil {
		t.Fatal("an input accept after the terminal drop must be refused")
	}
	rmEst := append(append([]ConfigOp{}, ok...), rmWhere(filter, map[string]string{"comment": commentInputEst}))
	if err := ValidateInputChainPlan(rmEst); err == nil {
		t.Fatal("removing the established accept after the drop must be refused")
	}
}

// Every plan builder that can emit the terminal drop must pass the guard.
func TestAllPlansPassInputChainValidation(t *testing.T) {
	type plan struct {
		name string
		ops  []ConfigOp
	}
	var plans []plan
	for _, hs := range []bool{false, true} {
		for _, pppoe := range []bool{false, true} {
			for _, ap := range []bool{false, true} {
				var req NetworkConfigRequest
				req.Services.Hotspot = hs
				req.Services.PPPoE = pppoe
				req.PPPoE.Enabled = pppoe
				req.Hotspot.GatewayCIDR = "10.10.0.1/24"
				req.Bridge.Ports = []string{"ether3", "ether4", "sfp1"}
				req.WiFi.Enabled = true
				req.WiFi.Interface = "wifi1"
				req.WiFi.SSID = "Test"
				req.WANInterface = "ether1"
				if ap {
					req.AccessPointUplinks = []string{"ether4"}
				}
				plans = append(plans, plan{"network-config", NetworkConfigOps(req, "syn-test")})
			}
		}
	}
	plans = append(plans,
		plan{"hardening", HardeningPackOps()},
		plan{"hardening-full", HardeningPackFull(HardeningPackParams{MgmtSubnet: "10.0.0.0/24", HubAddress: "10.0.0.1"})},
	)
	for _, st := range Stage2Plan(Stage2Spec{}, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "s", "", "", "") {
		plans = append(plans, plan{"stage2/" + st.ID, st.Ops})
	}
	sawDrop := 0
	for _, p := range plans {
		if err := ValidateInputChainPlan(p.ops); err != nil {
			t.Errorf("%s: %v", p.name, err)
		}
		for _, op := range p.ops {
			if isTerminalInputDrop(op) {
				sawDrop++
			}
		}
	}
	if sawDrop == 0 {
		t.Fatal("expected at least one plan with a terminal input drop")
	}
}

// --- firewall model simulation ----------------------------------------------

// fwRule is one /ip firewall filter entry in the model router.
type fwRule map[string]string

// fwPacket is a packet arriving on the router's input chain.
type fwPacket struct {
	name    string
	state   string // new | established | related | invalid
	proto   string
	src     string
	srcPort int
	dstPort int
	inIface string
}

// fwModel is a RouterOS input chain: first matching rule wins, default
// accept (no defconf — the 173 spare router had none).
type fwModel struct{ rules []fwRule }

func (m *fwModel) apply(t *testing.T, op ConfigOp) {
	if op.Menu != "/ip/firewall/filter" {
		return
	}
	switch op.Action {
	case OpActionRemoveWhere:
		keep := m.rules[:0]
		for _, r := range m.rules {
			match := true
			for k, v := range op.Match {
				if r[k] != v {
					match = false
				}
			}
			if !match {
				keep = append(keep, r)
			}
		}
		m.rules = keep
	case OpActionAdd:
		if _, ok := op.Params["place-before"]; ok {
			t.Fatalf("model does not support place-before: %+v", op)
		}
		r := fwRule{}
		for k, v := range op.Params {
			r[k] = v
		}
		m.rules = append(m.rules, r)
	}
}

func (m *fwModel) verdict(p fwPacket) string {
	for _, r := range m.rules {
		if r["chain"] != "input" || r["disabled"] == "yes" {
			continue
		}
		if cs := r["connection-state"]; cs != "" && !strings.Contains(cs, p.state) {
			continue
		}
		if pr := r["protocol"]; pr != "" && pr != p.proto {
			continue
		}
		if dp := r["dst-port"]; dp != "" && !portListHas(dp, p.dstPort) {
			continue
		}
		if sp := r["src-port"]; sp != "" && !portListHas(sp, p.srcPort) {
			continue
		}
		if in := r["in-interface"]; in != "" && in != p.inIface {
			continue
		}
		if sa := r["src-address"]; sa != "" {
			_, n, err := net.ParseCIDR(sa)
			if err != nil {
				n = &net.IPNet{IP: net.ParseIP(sa), Mask: net.CIDRMask(32, 32)}
			}
			if !n.Contains(net.ParseIP(p.src)) {
				continue
			}
		}
		if r["in-interface-list"] != "" || r["src-address-list"] != "" || r["dst-address"] != "" || r["hotspot"] != "" {
			continue // guest/hotspot-scoped rules never match tunnel or WAN traffic here
		}
		return r["action"]
	}
	return "accept"
}

// mustStayUp are the flows that kept failing on the 173 spare router.
var mustStayUp = []fwPacket{
	{name: "hub API session (established)", state: "established", proto: "tcp", src: "10.0.0.1", srcPort: 40000, dstPort: 8728, inIface: "wg-syntropy"},
	{name: "hub API reconnect (new)", state: "new", proto: "tcp", src: "10.0.0.1", srcPort: 40001, dstPort: 8728, inIface: "wg-syntropy"},
	{name: "hub ping over tunnel", state: "new", proto: "icmp", src: "10.0.0.1", inIface: "wg-syntropy"},
	{name: "WireGuard handshake", state: "new", proto: "udp", src: "203.0.113.9", srcPort: 51820, dstPort: 13231, inIface: "ether1"},
	{name: "DNS/NTP/fetch reply on WAN", state: "established", proto: "udp", src: "1.1.1.1", srcPort: 53, dstPort: 50000, inIface: "ether1"},
	{name: "HTTPS fetch reply on WAN", state: "established", proto: "tcp", src: "173.212.201.114", srcPort: 443, dstPort: 50001, inIface: "ether1"},
	{name: "DHCP renew reply on WAN", state: "new", proto: "udp", src: "192.168.1.1", srcPort: 67, dstPort: 68, inIface: "ether1"},
}

// stage1Seed is the input chain the staged Connect script leaves behind.
func stage1Seed() *fwModel {
	return &fwModel{rules: []fwRule{{"chain": "input", "action": "accept", "protocol": "udp", "dst-port": "13231", "comment": "syntropy-wg-listen"}}}
}

func runPlanThroughModel(t *testing.T, m *fwModel, ops []ConfigOp) (failedAt int, flow string) {
	t.Helper()
	for i, op := range ops {
		m.apply(t, op)
		for _, p := range mustStayUp {
			if v := m.verdict(p); v != "accept" {
				return i, p.name
			}
		}
	}
	return -1, ""
}

// The model reproduces the 2026-12-02 failure: the old plan's bare terminal
// drop cuts the hub API session.
func TestFirewallModelReproducesFinalDropLockout(t *testing.T) {
	m := stage1Seed()
	old := []ConfigOp{
		addOp("/ip/firewall/filter", map[string]string{"chain": "input", "action": "accept", "protocol": "udp", "dst-port": "53,67", "in-interface": GuestVLANName, "comment": "syntropy-hs-dns"}),
		terminalInputDropOp(),
	}
	if at, flow := runPlanThroughModel(t, m, old); at != 1 || !strings.Contains(flow, "API session") {
		t.Fatalf("model must cut the API session at the bare drop, got op=%d flow=%q", at, flow)
	}
}

// The Hotspot & PPPoE apply keeps the hub API session (and WAN replies)
// alive through every op, on a router with only the stage-1 rules and on a
// re-apply over its own previous result.
func TestNetworkConfigKeepsAPISessionAliveThroughFirewallModel(t *testing.T) {
	var req NetworkConfigRequest
	req.Services.Hotspot = true
	req.Hotspot.GatewayCIDR = "10.10.0.1/24"
	req.Bridge.Ports = []string{"ether3", "ether4", "ether5", "ether6", "ether7", "ether8", "sfp1"}
	req.WiFi.Enabled = true
	req.WiFi.Interface = "wifi1"
	req.WiFi.SSID = "DANJENGRE WiFi"
	req.WANInterface = "ether1"
	ops := NetworkConfigOps(req, "syn-db1a9a62d0b")
	m := stage1Seed()
	if at, flow := runPlanThroughModel(t, m, ops); at >= 0 {
		t.Fatalf("op %d (%s %s) blocked %q", at, ops[at].Menu, ops[at].Action, flow)
	}
	// A router already stuck in the bad state (final drop, no est) heals.
	stuck := stage1Seed()
	stuck.apply(t, terminalInputDropOp())
	if stuck.verdict(mustStayUp[0]) != "drop" {
		t.Fatal("stuck fixture must drop the API session")
	}
	// (the hub cannot reach a stuck router; the operator's recovery snippet
	// restores the accepts, then the re-apply must converge cleanly)
	stuck.rules = stage1Seed().rules
	for pass := 0; pass < 2; pass++ {
		if at, flow := runPlanThroughModel(t, m, ops); at >= 0 {
			t.Fatalf("re-apply pass %d: op %d blocked %q", pass, at, flow)
		}
	}
	drops := 0
	for i, r := range m.rules {
		if r["comment"] == commentInputFinalDrop {
			drops++
			if i != len(m.rules)-1 {
				t.Fatalf("terminal drop must be the last input rule, at %d of %d", i, len(m.rules))
			}
		}
	}
	if drops != 1 {
		t.Fatalf("want exactly one terminal drop after re-apply, got %d", drops)
	}
	// Guests still cannot reach the router's API.
	guest := fwPacket{state: "new", proto: "tcp", src: "10.10.0.50", srcPort: 5000, dstPort: 8728, inIface: GuestVLANName}
	if v := m.verdict(guest); v == "accept" {
		t.Fatal("guest VLAN must not reach the router API")
	}
}

func TestIsTunnelTimeout(t *testing.T) {
	for _, m := range []string{"read tcp 10.0.0.1:51370->10.0.0.2:8728: i/o timeout", "dial tcp 10.0.0.2:8728: i/o timeout", "EOF"} {
		if !isTunnelTimeout(m) {
			t.Errorf("%q should be a tunnel timeout", m)
		}
	}
	if isTunnelTimeout("failure: already have such entry") {
		t.Error("a RouterOS trap is not a tunnel timeout")
	}
}

// The fallback paste must not tear down a working WAN, must heal a router
// left with a bare terminal drop, and must name each failure cause.
func TestFetchImportCommandFallbackSafety(t *testing.T) {
	cmd := FetchImportCommand("https://app.example.com/v1/network-config/tok/rsc", "syntropy-network.rsc", "ether1", true)
	bound := `:if ([:len [/ip dhcp-client find where interface=ether1 status=bound]] = 0) do={ :do { /ip dhcp-client remove [find interface=ether1] }`
	if !strings.Contains(cmd, bound) {
		t.Fatalf("dhcp-client may be replaced only when not bound:\n%s", cmd)
	}
	if strings.Count(cmd, "/ip dhcp-client remove") != 1 {
		t.Fatal("exactly one guarded dhcp-client remove")
	}
	heal := strings.Index(cmd, "comment=syntropy-input-est place-before=[find where comment=\"syntropy-input-final-drop\"]")
	fetch := strings.Index(cmd, "/tool fetch")
	if heal < 0 || heal > fetch {
		t.Fatal("missing established accept must be restored before the fetch")
	}
	if strings.Contains(cmd, "/ip firewall filter remove") {
		t.Fatal("the paste must not remove firewall rules")
	}
	for _, want := range []string{"$wi < 30", "no DHCP lease after 30s", "no active default route", ":resolve app.example.com", "DNS cannot resolve", "router clock", "system ntp client set enabled=yes"} {
		if !strings.Contains(cmd, want) {
			t.Errorf("fallback paste missing %q", want)
		}
	}
	if strings.Contains(cmd, "check-certificate=no") {
		t.Fatal("public FQDN keeps certificate validation")
	}
	ip := FetchImportCommand("https://173.212.201.114/v1/x/rsc", "f.rsc", "ether1", true)
	if strings.Contains(ip, ":resolve") || !strings.Contains(ip, "check-certificate=no") {
		t.Fatal("raw-IP host: no DNS check, lab cert mode")
	}
}
