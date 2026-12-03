package fleet

import (
	"fmt"
	"net/url"
	"strings"
)

// ValidateStage2Plan rejects plans that cannot produce a working captive
// portal or that contain unsafe operations. It runs before any router mutation.
func ValidateStage2Plan(steps []Stage2Step) error {
	hasHotspot := false
	hasRadius := false
	hasHTML := false
	hasWalledGarden := false
	for _, step := range steps {
		switch step.ID {
		case "hotspot":
			hasHotspot = true
		case "radius":
			if len(step.Ops) > 0 {
				hasRadius = true
			}
		}
		for _, op := range step.Ops {
			if op.Action == OpActionEnsureHotspotHTML {
				hasHTML = true
				base := strings.TrimSpace(op.Params["base_url"])
				u, err := url.Parse(base)
				if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
					return fmt.Errorf("hotspot HTML base_url is invalid")
				}
				if strings.TrimSpace(op.Params["slug"]) == "" {
					return fmt.Errorf("hotspot HTML portal slug is required")
				}
			}
			if op.Menu == "/ip/hotspot/walled-garden" && op.Action == OpActionAdd && op.Params["comment"] == "syntropy-portal" {
				hasWalledGarden = true
				if strings.TrimSpace(op.Params["dst-host"]) == "" {
					return fmt.Errorf("portal walled-garden dst-host is required")
				}
			}
		}
	}
	if hasHotspot {
		if !hasRadius {
			return fmt.Errorf("hotspot plan requires RADIUS configuration")
		}
		if !hasHTML {
			return fmt.Errorf("hotspot plan requires the captive HTML bundle")
		}
		if !hasWalledGarden {
			return fmt.Errorf("hotspot plan requires the portal walled-garden entry")
		}
	}
	for _, step := range steps {
		if err := ValidateInputChainPlan(step.Ops); err != nil {
			return fmt.Errorf("%s: %w", step.ID, err)
		}
	}
	return nil
}
