package fleet

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

// HotspotGatewayIP is the hotspot bridge address of one router, the DNS-free
// target the captive portal posts credentials to. Sources, most specific
// first: the applied Configuration (stage2_spec_applied), the Phase-B
// desired_network_config, then an IP host in hotspot_login_base_url. Empty
// when none is known, so the portal falls back to the router's own
// link-login instead of guessing another router's subnet.
func HotspotGatewayIP(stage2Applied, desiredNetwork json.RawMessage, loginBaseURL *string) string {
	if ip := gatewayFromStage2(stage2Applied); ip != "" {
		return ip
	}
	if ip := gatewayFromNetworkConfig(desiredNetwork); ip != "" {
		return ip
	}
	if loginBaseURL != nil {
		raw := strings.TrimSpace(*loginBaseURL)
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		if u, err := url.Parse(raw); err == nil {
			return privateGatewayIP(u.Hostname())
		}
	}
	return ""
}

func gatewayFromStage2(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var spec Stage2Spec
	if json.Unmarshal(raw, &spec) != nil {
		return ""
	}
	spec.Normalize()
	for _, svc := range spec.Services {
		if svc.Mode != "hotspot" || !svc.Enabled {
			continue
		}
		gw := strings.TrimSpace(svc.GatewayCIDR)
		if gw == "" {
			gw = "10.20.0.1/24" // planHotspotPlane default
		}
		_, host := splitCIDR(gw)
		return privateGatewayIP(host)
	}
	return ""
}

func gatewayFromNetworkConfig(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var req NetworkConfigRequest
	if json.Unmarshal(raw, &req) != nil || !req.Services.Hotspot {
		return ""
	}
	gw := strings.TrimSpace(req.Hotspot.GatewayCIDR)
	if gw == "" {
		// networkConfigPlan defaults.
		if req.Hotspot.CustomSubnet {
			gw = "10.54.0.1/16"
		} else {
			gw = "10.10.0.1/24"
		}
	}
	_, host := splitCIDR(gw)
	return privateGatewayIP(host)
}

// privateGatewayIP returns host when it is an RFC 1918 IPv4 literal.
func privateGatewayIP(host string) string {
	ip := net.ParseIP(strings.TrimSpace(host)).To4()
	if ip == nil || !ip.IsPrivate() {
		return ""
	}
	return ip.String()
}

// RouterHotspotGatewayIP loads the sources HotspotGatewayIP reads. The caller
// must already carry the router's resolved org (portal paths do). The Phase-B
// desired_network_config counts only once its apply completed: it is stored
// for failed and still-pending applies too, and an address the router never
// took is a dead end for the portal's login handoff.
func (s *Service) RouterHotspotGatewayIP(ctx context.Context, routerID uuid.UUID) string {
	if s == nil || s.pool == nil {
		return ""
	}
	var applied, desired []byte
	var login *string
	if err := s.pool.QueryRow(ctx, `
		SELECT stage2_spec_applied,
		       CASE WHEN setup_completed_at IS NOT NULL THEN desired_network_config END,
		       hotspot_login_base_url
		FROM routers WHERE id = $1
	`, routerID).Scan(&applied, &desired, &login); err != nil {
		return ""
	}
	return HotspotGatewayIP(applied, desired, login)
}
