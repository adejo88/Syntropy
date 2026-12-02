package fleet

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

// ApplyStage2 runs remaining Stage2Plan steps over the tunnel, persisting a
// cursor so a retry resumes. Call only after a live handshake (Connected).
func (s *Service) ApplyStage2(ctx context.Context, orgID, routerID uuid.UUID) error {
	if bootstrapFrozen(routerID) {
		return ErrBootstrapFrozen
	}
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return err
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
	if status == ProvisionStatusReady {
		return nil
	}
	if status != ProvisionStatusConnected && status != ProvisionStatusConfiguring && status != ProvisionStatusFailed {
		return fmt.Errorf("%w: Configuration requires connected status, have %q", ErrInvalidInput, status)
	}
	var spec Stage2Spec
	if len(raw) > 0 {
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
	adminUser, _, _ := s.existingRouterAdmin(ctx, orgID, routerID)

	steps := Stage2Plan(spec, tunnelIP, s.hubWGAddress(), radiusHost, authPort, acctPort, nc.orgSecret, edgeUser, macAuth, adminUser)
	if _, err := s.pool.Exec(ctx, `
		UPDATE routers SET provision_status = $2, stage_detail = $3, stage_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, routerID, ProvisionStatusConfiguring, "starting Configuration"); err != nil {
		return err
	}

	for i, step := range steps {
		if cursor > i {
			continue
		}
		if len(step.Ops) == 0 {
			cursor = i + 1
			continue
		}
		out, perr := s.PushRouterOps(ctx, orgID, routerID, auth.RoleOwner, step.Ops)
		if perr != nil {
			return s.failStage2(ctx, routerID, step, perr.Error())
		}
		if !out.Applied {
			reason := out.Reason
			if reason == "" {
				reason = "not applied"
			}
			return s.failStage2(ctx, routerID, step, reason)
		}
		cursor = i + 1
		if _, err := s.pool.Exec(ctx, `
			UPDATE routers SET stage2_cursor = $2, stage_detail = $3, stage_updated_at = NOW(), updated_at = NOW()
			WHERE id = $1
		`, routerID, cursor, "completed "+step.ID); err != nil {
			return err
		}
		slog.Info("stage2 step applied", "router_id", routerID, "step", step.ID, "component", "fleet")
	}

	// Telemetry over the tunnel (same as the legacy auto-hardening chain).
	if telOps, terr := s.MetricsEnableOps(ctx, routerID); terr != nil {
		slog.Warn("stage2 telemetry ops unavailable", "error", terr, "component", "fleet")
	} else if tout, terr := s.PushRouterOps(ctx, orgID, routerID, auth.RoleOwner, telOps); terr != nil || !tout.Applied {
		slog.Warn("stage2 telemetry deferred", "error", terr, "reason", tout.Reason, "component", "fleet")
	}

	// Factory admin disable only after the named admin can log in (C4).
	if disable, derr := s.PushGuardedAdminDisable(ctx, orgID, routerID); derr == nil && !disable.Applied {
		slog.Warn("stage2 admin disable deferred", "reason", disable.Reason, "component", "fleet")
	}

	spec.Normalize()
	applied, _ := json.Marshal(spec.RedactSecrets())
	_, err = s.pool.Exec(ctx, `
		UPDATE routers SET provision_status = $2, stage2_cursor = $3,
			stage2_spec_applied = $4::jsonb,
			provision_stage = CASE
				WHEN stage_rank(provision_stage) < stage_rank('hardened') THEN 'hardened'
				ELSE provision_stage END,
			stage_detail = 'Configuration complete',
			stage_updated_at = NOW(), hardening_pushed_at = COALESCE(hardening_pushed_at, NOW()),
			updated_at = NOW()
		WHERE id = $1
	`, routerID, ProvisionStatusReady, cursor, applied)
	return err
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
func (s *Service) QueueStage2Apply(ctx context.Context, orgID, routerID uuid.UUID) error {
	if bootstrapFrozen(routerID) {
		return ErrBootstrapFrozen
	}
	// Cast $2 explicitly to uuid everywhere. A bare $2::text (for the
	// payload) makes Postgres infer the parameter as text, then
	// `aggregate_id = $2` fails with "operator does not exist: uuid = text".
	_, err := s.pool.Exec(ctx, `
		INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
		SELECT $1, 'router', $2::uuid, 'router_stage2', jsonb_build_object('router_id', ($2::uuid)::text)
		WHERE NOT EXISTS (
			SELECT 1 FROM outbox o
			WHERE o.event_type = 'router_stage2' AND o.aggregate_id = $2::uuid
			  AND o.status IN ('pending', 'processing')
		)
		AND EXISTS (
			SELECT 1 FROM routers r
			WHERE r.id = $2::uuid AND r.org_id = $1
			  AND r.provision_status IN ($3, $4, $5)
		)
	`, orgID, routerID, ProvisionStatusConnected, ProvisionStatusConfiguring, ProvisionStatusFailed)
	return err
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
