package fleet

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// stage2CanonicalEdgePolicyNote is the fragment probe_capabilities emits for a
// group that already has every bit Configuration needs. It must stay aligned
// with hub-agent policyFlags (read|write|api|test|reboot|password|sensitive|policy).
const stage2CanonicalEdgePolicyNote = "group=read|write|api|test|reboot|password|sensitive|policy|ftp"

func edgePolicyProven(note string) bool {
	return strings.Contains(note, stage2CanonicalEdgePolicyNote)
}

func clipStage2Note(note string) string {
	note = strings.Join(strings.Fields(note), " ")
	if note == "" {
		return "no probe evidence"
	}
	if len(note) > 160 {
		return note[:160]
	}
	return note
}

// ensureStage2EdgePolicy accepts a syntropy-edge login whose group is already
// canonical. Connect creates that user and does not create the named full
// admin, so a missing admin is not a failure when the probe already proves
// the policy. The named admin is used only to repair an incomplete group.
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

	ok, note, probeErr := s.probeStage2EdgePolicy(ctx, routerID, peer)
	if probeErr == nil && ok {
		return nil
	}

	repairErr := s.repairStage2EdgePolicy(ctx, orgID, routerID, peer)
	if repairErr == nil {
		ok, note, probeErr = s.probeStage2EdgePolicy(ctx, routerID, peer)
		if probeErr == nil && ok {
			return nil
		}
	}
	shown := clipStage2Note(note)
	switch {
	case probeErr != nil && repairErr != nil:
		return fmt.Errorf("edge policy is incomplete (%s) and privileged repair failed: %v; probe: %w", shown, repairErr, probeErr)
	case repairErr != nil:
		return fmt.Errorf("edge policy is incomplete (%s) and privileged repair failed: %w", shown, repairErr)
	case probeErr != nil:
		return fmt.Errorf("edge capability probe failed: %w", probeErr)
	default:
		return fmt.Errorf("edge policy is incomplete (%s)", shown)
	}
}

func (s *Service) probeStage2EdgePolicy(ctx context.Context, routerID uuid.UUID, peer string) (bool, string, error) {
	edgeUser, edgePass, err := s.EnsureROSAPICredentials(ctx, routerID)
	if err != nil || edgePass == "" {
		return false, "", fmt.Errorf("edge credentials unavailable")
	}
	results, err := s.hub.ApplyOps(ctx, peer, edgeUser, edgePass, []ConfigOp{{
		Menu: "/system/resource", Action: OpActionProbeCapabilities,
	}})
	if err != nil {
		return false, "", fmt.Errorf("edge capability probe failed: %w", err)
	}
	if len(results) != 1 {
		return false, "", nil
	}
	if !results[0].OK {
		msg := results[0].Error
		if msg == "" {
			msg = "probe failed"
		}
		return false, msg, nil
	}
	return edgePolicyProven(results[0].Note), results[0].Note, nil
}

func (s *Service) repairStage2EdgePolicy(ctx context.Context, orgID, routerID uuid.UUID, peer string) error {
	adminUser, adminPass, adminErr := s.existingRouterAdmin(ctx, orgID, routerID)
	var adminFailure error
	if adminErr == nil && adminUser != "" && adminPass != "" {
		results, err := s.hub.ApplyOps(ctx, peer, adminUser, adminPass, []ConfigOp{{
			Menu: "/user/group", Action: OpActionRepairEdgePolicy,
		}})
		if err == nil && len(results) == 1 && results[0].OK {
			return nil
		}
		switch {
		case err != nil:
			adminFailure = err
		case len(results) == 0:
			adminFailure = fmt.Errorf("privileged policy repair returned no result")
		default:
			adminFailure = fmt.Errorf("%s", results[0].Error)
		}
	} else if adminErr != nil {
		adminFailure = adminErr
	} else {
		adminFailure = fmt.Errorf("named admin credential unavailable")
	}

	// A router whose group already has the policy bit can repair its own missing
	// file permission. The executor reopens the session after the group change so
	// the newly granted ftp policy applies. A group without policy still requires
	// the named full-management account and fails closed.
	edgeUser, edgePass, err := s.EnsureROSAPICredentials(ctx, routerID)
	if err != nil || edgePass == "" {
		return fmt.Errorf("named admin repair failed: %v; edge credentials unavailable", adminFailure)
	}
	results, err := s.hub.ApplyOps(ctx, peer, edgeUser, edgePass, []ConfigOp{{
		Menu: "/user/group", Action: OpActionRepairEdgePolicy,
	}})
	if err == nil && len(results) == 1 && results[0].OK {
		return nil
	}
	if err != nil {
		return fmt.Errorf("named admin repair failed: %v; edge self-repair failed: %w", adminFailure, err)
	}
	if len(results) == 0 {
		return fmt.Errorf("named admin repair failed: %v; edge self-repair returned no result", adminFailure)
	}
	return fmt.Errorf("named admin repair failed: %v; edge self-repair failed: %s", adminFailure, results[0].Error)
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
