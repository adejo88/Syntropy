package fleet

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

// ApplyStage2 runs remaining Stage2Plan steps over the tunnel, persisting a
// cursor so a retry resumes. Call only after a live handshake (Connected).
func (s *Service) ApplyStage2(ctx context.Context, orgID, routerID uuid.UUID, applyIDs ...uuid.UUID) error {
	if bootstrapFrozen(routerID) {
		return ErrBootstrapFrozen
	}
	applyID := uuid.Nil
	if len(applyIDs) > 0 {
		applyID = applyIDs[0]
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return err
	}
	var applyRec *stage2ApplyRecord
	if applyID != uuid.Nil {
		rec, err := s.loadStage2Apply(ctx, orgID, applyID)
		if err != nil {
			return err
		}
		if rec.RouterID != routerID {
			return fmt.Errorf("%w: apply/router mismatch", ErrInvalidInput)
		}
		if rec.Status == "ready" || rec.Status == "configured_unverified" {
			return nil
		}
		applyRec = &rec
	}
	var (
		status string
		cursor int
		raw    []byte
		tun    *string
	)
	err = s.pool.QueryRow(ctx, `
		SELECT COALESCE(provision_status, ''), stage2_cursor, stage2_spec, wg_allowed_ip::text
		FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(&status, &cursor, &raw, &tun)
	if err != nil {
		return err
	}
	if applyRec != nil {
		cursor = applyRec.CurrentStep
	}
	if status == ProvisionStatusReady && applyRec == nil {
		return nil
	}
	if status != ProvisionStatusConnected && status != ProvisionStatusConfiguring && status != ProvisionStatusFailed {
		return fmt.Errorf("%w: Configuration requires connected status, have %q", ErrInvalidInput, status)
	}
	var spec Stage2Spec
	if applyRec != nil {
		spec = applyRec.Spec
	} else if len(raw) > 0 {
		_ = json.Unmarshal(raw, &spec)
	}
	if spec.WANInterface == "" {
		spec.WANInterface = r.WANInterface
	}
	if spec.NasIdentifier == "" {
		spec.NasIdentifier = r.NasIdentifier
	}
	if spec.PortalSlug == "" {
		spec.PortalSlug = r.PortalSlug
	}
	if strings.TrimSpace(spec.PortalHost) == "" {
		spec.PortalHost = s.portalHost
	}
	spec.APIHost = hostFromURL(s.apiBase)
	if spec.HotspotDNSName == "" && r.HotspotDNSName != nil {
		spec.HotspotDNSName = *r.HotspotDNSName
	}

	tunnelIP := ""
	if tun != nil {
		tunnelIP = *tun
	}
	nc, nerr := s.enrollNetContext(ctx, orgID)
	if nerr != nil {
		return nerr
	}
	radiusHost, authPort, acctPort := enrollRadiusTarget(s.hubWGAddress(), nc.radiusHost, nc.radiusAuthPort, nc.radiusAcctPort)
	edgeUser, _, _ := s.EnsureROSAPICredentials(ctx, routerID)
	macAuth, _ := s.EnsureMACAuthPassword(ctx, orgID, routerID)
	adminUser, adminPass, _ := s.existingRouterAdmin(ctx, orgID, routerID)
	spec.AdminUser = adminUser
	spec.AdminPass = adminPass

	steps := Stage2Plan(spec, tunnelIP, s.hubWGAddress(), radiusHost, authPort, acctPort, nc.orgSecret, edgeUser, macAuth, adminUser)
	if err := ValidateStage2Plan(steps); err != nil {
		return s.failStage2WithApply(ctx, routerID, applyID, -1, Stage2Step{ID: "plan_validation"}, err.Error())
	}
	if err := s.markStage2ApplyRunning(ctx, applyID); err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE routers SET provision_status = $2, stage_detail = $3, stage_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, routerID, ProvisionStatusConfiguring, "starting Configuration"); err != nil {
		return err
	}

	if err := s.ensureStage2EdgePolicy(ctx, orgID, routerID); err != nil {
		return s.failStage2WithApply(ctx, routerID, applyID, -1, Stage2Step{ID: "preflight"}, err.Error())
	}

	for i, step := range steps {
		if cursor > i {
			_ = s.recordStage2Step(ctx, applyID, i, step.ID, nil, "skipped", "", "already completed in a previous apply")
			continue
		}
		if len(step.Ops) == 0 {
			cursor = i + 1
			if err := s.updateStage2Cursor(ctx, routerID, applyID, cursor, "completed "+step.ID); err != nil {
				return err
			}
			_ = s.recordStage2Step(ctx, applyID, i, step.ID, nil, "skipped", "", "no operations required")
			continue
		}
		out, perr := s.PushRouterOps(ctx, orgID, routerID, auth.RoleOwner, step.Ops)
		if perr != nil {
			return s.failStage2WithApply(ctx, routerID, applyID, i, step, redactCoAReason(perr.Error(), spec.AdminPass, ""))
		}
		if !out.Applied {
			reason := redactCoAReason(out.Reason, spec.AdminPass, "")
			if reason == "" {
				reason = "not applied"
			}
			return s.failStage2WithApply(ctx, routerID, applyID, i, step, reason)
		}
		cursor = i + 1
		if err := s.updateStage2Cursor(ctx, routerID, applyID, cursor, "completed "+step.ID); err != nil {
			return err
		}
		_ = s.recordStage2Step(ctx, applyID, i, step.ID, nil, "applied", "", "")
		slog.Info("stage2 step applied", "router_id", routerID, "step", step.ID, "apply_id", applyID, "component", "fleet")
	}

	if err := s.verifyStage2HotspotReady(ctx, orgID, routerID, spec); err != nil {
		return s.failStage2WithApply(ctx, routerID, applyID, len(steps), Stage2Step{ID: "verification"}, err.Error())
	}

	// Telemetry over the tunnel (same as the legacy auto-hardening chain).
	if telOps, terr := s.MetricsEnableOps(ctx, routerID); terr != nil {
		slog.Warn("stage2 telemetry ops unavailable", "error", terr, "component", "fleet")
	} else if tout, terr := s.PushRouterOps(ctx, orgID, routerID, auth.RoleOwner, telOps); terr != nil || !tout.Applied {
		slog.Warn("stage2 telemetry deferred", "error", terr, "reason", tout.Reason, "component", "fleet")
	}

	// Factory admin disable only after the named admin can log in (C4).
	if disable, derr := s.PushGuardedAdminDisable(ctx, orgID, routerID); derr == nil && !disable.Applied {
		slog.Warn("stage2 admin disable deferred", "reason", redactCoAReason(disable.Reason, spec.AdminPass, ""), "component", "fleet")
	}

	spec.Normalize()
	applied, _ := json.Marshal(spec.RedactSecrets())
	_, err = s.pool.Exec(ctx, `
		UPDATE routers SET provision_status = $2, stage2_cursor = $3,
			stage2_spec_applied = $4::jsonb,
			provision_stage = CASE
				WHEN stage_rank(provision_stage) < stage_rank('hardened') THEN 'hardened'
				ELSE provision_stage END,
			stage_detail = 'Configuration verified — awaiting a real guest portal test',
			stage_updated_at = NOW(), hardening_pushed_at = COALESCE(hardening_pushed_at, NOW()),
			updated_at = NOW()
		WHERE id = $1
	`, routerID, ProvisionStatusConfiguring, cursor, applied)
	if err != nil {
		return err
	}
	_ = s.patchRouterHealth(ctx, orgID, routerID, routerHealthPatch{
		tunnel: boolPtr(true), api: boolPtr(true), radius: boolPtr(true),
		portal: boolPtr(false), config: boolPtr(true),
	})
	return s.finishStage2Apply(ctx, applyID, "configured_unverified", "", "")
}

// syncCanonicalWalledGarden pushes the Connect-script allowlist onto an
// online router. Stage 2 already includes it, but a Ready router does not
// replay that plan until the operator changes the spec.
func (s *Service) syncCanonicalWalledGarden(ctx context.Context, orgID, routerID uuid.UUID) error {
	portal := strings.TrimSpace(s.portalHost)
	var raw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT stage2_spec FROM routers WHERE id = $1 AND org_id = $2
	`, routerID, orgID).Scan(&raw)
	if err != nil {
		return err
	}
	var spec Stage2Spec
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &spec)
	}
	if strings.TrimSpace(spec.PortalHost) != "" {
		portal = spec.PortalHost
	}
	// PortalHost alone is not a hotspot. Normalize would invent one from it.
	if len(spec.Services) == 0 && spec.HotspotDNSName == "" && spec.HSGatewayCIDR == "" && len(spec.BridgePorts) == 0 {
		return nil
	}
	spec.Normalize()
	hs := spec.FirstService(ServiceModeHotspot)
	if hs == nil || !hs.Enabled {
		return nil
	}
	ops := hotspotWalledGardenOps(portal, hostFromURL(s.apiBase), hs.WalledGarden)
	if len(ops) == 0 {
		return nil
	}
	out, pushErr := s.PushRouterOps(ctx, orgID, routerID, auth.RoleOwner, ops)
	if pushErr != nil {
		return pushErr
	}
	if !out.Applied {
		if out.Reason == "" {
			return fmt.Errorf("walled garden was not applied")
		}
		return fmt.Errorf("%s", out.Reason)
	}
	slog.Info("walled garden synced", "router", routerID, "ops", len(ops), "component", "fleet")
	return nil
}

func (s *Service) failStage2(ctx context.Context, routerID uuid.UUID, step Stage2Step, reason string) error {
	detail := "Configuration failed at " + step.ID + ": " + reason
	if len(detail) > 400 {
		detail = detail[:400]
	}
	_, _ = s.pool.Exec(ctx, `
		UPDATE routers SET provision_status = $2, stage_detail = $3, stage_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, routerID, ProvisionStatusFailed, detail)
	return fmt.Errorf("%s", detail)
}

// MarkStage1Connected records a proven WireGuard handshake. Stage 2 is not
// queued automatically — the operator reviews the wizard (or accepts
// defaults) and clicks Apply, which calls QueueStage2Apply.
func (s *Service) MarkStage1Connected(ctx context.Context, orgID, routerID uuid.UUID) error {
	if bootstrapFrozen(routerID) {
		return ErrBootstrapFrozen
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE routers SET provision_status = $3,
			stage_detail = 'wireguard handshake confirmed — review Configuration in the portal',
			stage_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND org_id = $2
		  AND provision_status IN ($4, $5)
	`, routerID, orgID, ProvisionStatusConnected, ProvisionStatusPendingPaste, ProvisionStatusFailed)
	return err
}

// QueueStage2Apply enqueues a router_stage2 outbox event so the worker
// runs ApplyStage2. The operator must have a saved, valid spec.
func (s *Service) QueueStage2Apply(ctx context.Context, orgID, routerID uuid.UUID) (uuid.UUID, error) {
	if bootstrapFrozen(routerID) {
		return uuid.Nil, ErrBootstrapFrozen
	}
	applyID, err := s.createStage2Apply(ctx, orgID, routerID, s.currentStage2SpecForQueue(ctx, orgID, routerID))
	if err != nil {
		return uuid.Nil, err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		SELECT $1, 'router', $2::uuid, 'router_stage2', jsonb_build_object('router_id', ($2::uuid)::text, 'apply_id', $3::text)
		WHERE NOT EXISTS (
			SELECT 1 FROM outbox o
			WHERE o.event_type = 'router_stage2' AND o.aggregate_id = $2::uuid
			  AND o.status IN ('pending', 'processing')
		)
		AND EXISTS (
			SELECT 1 FROM routers r
			WHERE r.id = $2::uuid AND r.org_id = $1
			  AND r.provision_status IN ($4, $5, $6)
		)
	`, orgID, routerID, applyID.String(), ProvisionStatusConnected, ProvisionStatusConfiguring, ProvisionStatusFailed)
	return applyID, err
}

// queueStagedConnected promotes pending_paste routers that already have a
// fresh handshake (worker path). The confirm endpoint does the same when the
// router polls, so either side can win the race; MarkStage1Connected is
// idempotent.
func (s *Service) queueStagedConnected(ctx context.Context) {
	if s.pool == nil {
		return
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id FROM routers
		WHERE provision_status = $1
		  AND status = 'online'
		  AND last_handshake_at IS NOT NULL
		  AND last_handshake_at > NOW() - INTERVAL '3 minutes'
	`, ProvisionStatusPendingPaste)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, org uuid.UUID
		if err := rows.Scan(&id, &org); err != nil {
			continue
		}
		if err := s.MarkStage1Connected(ctx, org, id); err != nil {
			slog.Warn("stage1 connect queue", "router", id, "error", err, "component", "fleet")
		}
	}
}
