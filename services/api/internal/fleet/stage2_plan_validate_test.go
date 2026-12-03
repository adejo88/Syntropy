package fleet

import "testing"

func validHotspotPlan() []Stage2Step {
	spec := Stage2Spec{
		WANInterface: "ether1",
		PortalHost:   "https://portal.example.com",
		PortalSlug:   "demo-gate",
		Services: []Stage2Service{{
			Mode: ServiceModeHotspot, Enabled: true, Interfaces: []string{"ether3"},
			GatewayCIDR: "10.20.0.1/24", PoolRanges: "10.20.0.10-10.20.0.250", DNSName: "login.hotspot",
		}},
	}
	return Stage2Plan(spec, "10.0.0.7", "10.0.0.1", "10.0.0.1", 1812, 1813, "s", "", "", "")
}

func TestValidateStage2PlanRequiresPortalBundle(t *testing.T) {
	steps := validHotspotPlan()
	if err := ValidateStage2Plan(steps); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
	for i, step := range steps {
		for j, op := range step.Ops {
			switch op.Action {
			case OpActionEnsureHotspotHTML:
				steps[i].Ops[j].Params["base_url"] = "not-a-url"
				if err := ValidateStage2Plan(steps); err == nil {
					t.Fatal("invalid HTML base URL must be rejected")
				}
				steps[i].Ops[j].Params["base_url"] = "https://portal.example.com"
			case OpActionAdd:
				if op.Menu == "/ip/hotspot/walled-garden" && op.Params["comment"] == "syntropy-portal" {
					steps[i].Ops = append(steps[i].Ops[:j], steps[i].Ops[j+1:]...)
					if err := ValidateStage2Plan(steps); err == nil {
						t.Fatal("removing the portal walled-garden must be rejected")
					}
					return
				}
			}
		}
	}
	t.Fatal("valid plan did not contain a portal walled-garden op")
}

func TestValidateStage2PlanRejectsHotspotWithoutPortal(t *testing.T) {
	steps := validHotspotPlan()
	for i := range steps {
		steps[i].Ops = nil
	}
	if err := ValidateStage2Plan(steps); err == nil {
		t.Fatal("an empty hotspot plan must not pass validation")
	}
}
