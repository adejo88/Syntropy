package ros

import "testing"

func TestStage2GuardedActionsValidation(t *testing.T) {
	cases := []Op{
		{Menu: "/system/resource", Action: OpProbeCapabilities},
		{Menu: "/user/group", Action: OpRepairEdgePolicy},
		{Menu: "/ip/hotspot", Action: OpEnsureHotspotHTML, Params: map[string]string{"base_url": "https://api.example.com", "slug": "demo-gate"}},
		{Menu: "/ip/hotspot", Action: OpVerifyHotspotReady, Params: map[string]string{"slug": "demo-gate", "dns_name": "login.hotspot"}},
	}
	if err := ValidateOps(cases); err != nil {
		t.Fatalf("guarded actions rejected: %v", err)
	}
	for _, op := range []Op{
		{Menu: "/system/resource", Action: OpProbeCapabilities, Params: map[string]string{"unexpected": "x"}},
		{Menu: "/ip/hotspot", Action: OpEnsureHotspotHTML, Params: map[string]string{"base_url": "https://api.example.com"}},
		{Menu: "/ip/hotspot", Action: OpEnsureHotspotHTML, Params: map[string]string{"slug": "demo-gate"}},
	} {
		if err := ValidateOps([]Op{op}); err == nil {
			t.Fatalf("invalid op accepted: %+v", op)
		}
	}
}

func TestFullEdgePolicySatisfied(t *testing.T) {
	if fullEdgePolicySatisfied("read,write,api,test,reboot,password,sensitive,!local,!telnet,!ssh,!ftp,!web") {
		t.Fatal("legacy policy without policy bit must be incomplete")
	}
	if !fullEdgePolicySatisfied(edgeGroupPolicy) {
		t.Fatal("canonical policy must be complete")
	}
}

// The API accepts a probe only when the note contains this exact fragment.
// policyFlags used to omit test and reboot, so a healthy syntropy-edge group
// could never satisfy preflight.
func TestPolicyFlagsMatchThePreflightNote(t *testing.T) {
	got := policyFlags(edgeGroupPolicy)
	const want = "read|write|api|test|reboot|password|sensitive|policy|ftp"
	if got != want {
		t.Fatalf("policyFlags(%q)=%q, want %q", edgeGroupPolicy, got, want)
	}
}
