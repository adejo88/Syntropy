package fleet

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// ensureStage2EdgePolicy repairs the edge policy through the existing named
// management account when necessary. The edge account is used for a read-only
// verification afterwards; it is never used to elevate itself.
func (s *Service) ensureStage2EdgePolicy(ctx context.Context, orgID, routerID uuid.UUID) (retErr error) {
	defer func() {
		_, _ = s.pool.Exec(ctx, `
			UPDATE routers SET edge_policy_checked_at = NOW(), edge_policy_repair_error = $3
			WHERE id = $1 AND org_id = $2
		`, routerID, orgID, retErr)
	}()
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return err
	}
	st, err := s.GetRouterStatus(ctx, orgID, routerID)
	if err != nil {
		return err
	}
	if !st.Online || r.WGAllowedIP == nil || !s.hub.Enabled() {
		return fmt.Errorf("router offline or management tunnel unavailable")
	}
	peer := strings.Split(*r.WGAllowedIP, "/")[0]

	var repairErr error
	adminUser, adminPass, adminErr := s.existingRouterAdmin(ctx, orgID, routerID)
	if adminErr == nil && adminUser != "" && adminPass != "" {
		results, err := s.hub.ApplyOps(ctx, peer, adminUser, adminPass, []ConfigOp{{
			Menu: "/user/group", Action: OpActionRepairEdgePolicy,
		}})
		if err == nil && len(results) == 1 && results[0].OK {
			return nil
		}
		if err != nil {
			repairErr = err
		} else if len(results) == 0 {
			repairErr = fmt.Errorf("privileged policy repair returned no result")
		} else {
			repairErr = fmt.Errorf("%s", results[0].Error)
		}
	} else {
		repairErr = adminErr
	}

	edgeUser, edgePass, err := s.EnsureROSAPICredentials(ctx, routerID)
	if err != nil || edgePass == "" {
		if repairErr != nil {
			return fmt.Errorf("edge credentials unavailable; privileged repair failed: %w", repairErr)
		}
		return fmt.Errorf("edge credentials unavailable")
	}
	results, err := s.hub.ApplyOps(ctx, peer, edgeUser, edgePass, []ConfigOp{{
		Menu: "/system/resource", Action: OpActionProbeCapabilities,
	}})
	if err != nil {
		return fmt.Errorf("edge capability probe failed: %w", err)
	}
	if len(results) == 1 && results[0].OK && strings.Contains(results[0].Note, "group=read|write|api|test|reboot|password|sensitive|policy") {
		return nil
	}
	if repairErr != nil {
		return fmt.Errorf("edge policy is incomplete and privileged repair failed: %w", repairErr)
	}
	return fmt.Errorf("edge policy verification returned no evidence")
}

func (s *Service) verifyStage2HotspotReady(ctx context.Context, orgID, routerID uuid.UUID, spec Stage2Spec) error {
	hs := spec.FirstService(ServiceModeHotspot)
	if hs == nil || !hs.Enabled {
		return nil
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return err
	}
	st, err := s.GetRouterStatus(ctx, orgID, routerID)
	if err != nil {
		return err
	}
	if !st.Online || r.WGAllowedIP == nil || !s.hub.Enabled() {
		return fmt.Errorf("hotspot verification requires an online management tunnel")
	}
	user, pass, err := s.EnsureROSAPICredentials(ctx, routerID)
	if err != nil || pass == "" {
		return fmt.Errorf("hotspot verification credentials unavailable")
	}
	dnsName := strings.TrimSpace(hs.DNSName)
	if dnsName == "" {
		dnsName = DefaultHotspotDNSName
	}
	results, err := s.hub.ApplyOps(ctx, strings.Split(*r.WGAllowedIP, "/")[0], user, pass, []ConfigOp{{
		Menu: "/ip/hotspot", Action: OpActionVerifyHotspotReady,
		Params: map[string]string{"slug": spec.PortalSlug, "dns_name": dnsName},
	}})
	if err != nil {
		return err
	}
	if len(results) != 1 {
		return fmt.Errorf("hotspot verification returned %d results", len(results))
	}
	if !results[0].OK {
		return fmt.Errorf("%s", results[0].Error)
	}
	return nil
}

// reconcileEdgePolicies checks at most two online routers per handshake sweep.
// Successful and failed checks both back off for one hour, preventing repair
// loops while allowing periodic drift detection.
func (s *Service) reconcileEdgePolicies(ctx context.Context) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id FROM routers
		WHERE status = 'online'
		  AND last_handshake_at > NOW() - INTERVAL '3 minutes'
		  AND (edge_policy_checked_at IS NULL OR edge_policy_checked_at < NOW() - INTERVAL '1 hour')
		  AND NOT EXISTS (
		    SELECT 1 FROM router_stage2_applies a
		    WHERE a.router_id = routers.id AND a.status IN ('queued', 'running')
		  )
		ORDER BY edge_policy_checked_at NULLS FIRST, id
		LIMIT 2
	`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, orgID uuid.UUID
		if err := rows.Scan(&id, &orgID); err != nil {
			continue
		}
		if err := s.ensureStage2EdgePolicy(ctx, orgID, id); err != nil {
			// The error is persisted by the preflight itself; avoid hot-looping
			// invalid credentials or an unreachable router on the next sweep.
			continue
		}
	}
}
