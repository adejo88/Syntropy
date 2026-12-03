package fleet

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

type RouterHealth struct {
	TunnelOnline    bool       `json:"tunnel_online"`
	APIReady        bool       `json:"api_ready"`
	RadiusReady     bool       `json:"radius_ready"`
	PortalReady     bool       `json:"portal_ready"`
	ConfigReady     bool       `json:"config_ready"`
	VerifiedReadyAt *time.Time `json:"verified_ready_at,omitempty"`
	DegradedAt      *time.Time `json:"degraded_at,omitempty"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type routerHealthPatch struct {
	tunnel, api, radius, portal, config *bool
	verified, degraded                  bool
	inspection                          *string
}

func boolPtr(v bool) *bool { return &v }

func (s *Service) patchRouterHealth(ctx context.Context, orgID, routerID uuid.UUID, p routerHealthPatch) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO router_health (router_id, org_id)
		VALUES ($1, $2)
		ON CONFLICT (router_id) DO NOTHING
	`, routerID, orgID)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE router_health SET
			tunnel_online = COALESCE($3, tunnel_online),
			api_ready = COALESCE($4, api_ready),
			radius_ready = COALESCE($5, radius_ready),
			portal_ready = COALESCE($6, portal_ready),
			config_ready = COALESCE($7, config_ready),
			verified_ready_at = CASE WHEN $8 THEN NOW() ELSE verified_ready_at END,
			degraded_at = CASE WHEN $9 THEN NOW() ELSE degraded_at END,
			inspection = COALESCE($10, inspection),
			updated_at = NOW()
		WHERE router_id = $1 AND org_id = $2
	`, routerID, orgID, p.tunnel, p.api, p.radius, p.portal, p.config, p.verified, p.degraded, p.inspection)
	return err
}

func (s *Service) getRouterHealth(ctx context.Context, orgID, routerID uuid.UUID) (*RouterHealth, error) {
	var h RouterHealth
	err := s.pool.QueryRow(ctx, `
		SELECT tunnel_online, api_ready, radius_ready, portal_ready, config_ready,
		       verified_ready_at, degraded_at, updated_at
		FROM router_health WHERE router_id = $1 AND org_id = $2
	`, routerID, orgID).Scan(&h.TunnelOnline, &h.APIReady, &h.RadiusReady, &h.PortalReady,
		&h.ConfigReady, &h.VerifiedReadyAt, &h.DegradedAt, &h.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &h, nil
}

// InspectStage2Network captures read-only hotspot evidence for support.
func (s *Service) InspectStage2Network(ctx context.Context, orgID, routerID uuid.UUID) error {
	r, err := s.GetRouter(ctx, orgID, routerID)
	if err != nil {
		return err
	}
	st, err := s.GetRouterStatus(ctx, orgID, routerID)
	if err != nil {
		return err
	}
	if !st.Online || r.WGAllowedIP == nil || !s.hub.Enabled() {
		return fmt.Errorf("hotspot inspection requires an online management tunnel")
	}
	user, pass, err := s.EnsureROSAPICredentials(ctx, routerID)
	if err != nil || pass == "" {
		return fmt.Errorf("hotspot inspection credentials unavailable")
	}
	results, err := s.hub.ApplyOps(ctx, strings.Split(*r.WGAllowedIP, "/")[0], user, pass, []ConfigOp{{
		Menu: "/ip/hotspot", Action: OpActionInspectHotspot,
	}})
	if err != nil {
		return err
	}
	if len(results) != 1 || !results[0].OK {
		if len(results) == 1 {
			return fmt.Errorf("%s", results[0].Error)
		}
		return fmt.Errorf("hotspot inspection returned no result")
	}
	return s.patchRouterHealth(ctx, orgID, routerID, routerHealthPatch{inspection: &results[0].Note})
}

// CompleteGuestVerification records an operator-attested real guest test. It
// is deliberately not represented as an automated router or hub-side probe.
func (s *Service) CompleteGuestVerification(ctx context.Context, orgID, routerID, actor uuid.UUID, role auth.Role, method string) error {
	if !auth.CanWriteOrg(role) {
		return ErrForbidden
	}
	method = strings.ToLower(strings.TrimSpace(method))
	switch method {
	case "android", "ios", "manual":
	default:
		return fmt.Errorf("%w: guest verification method must be android, ios, or manual", ErrInvalidInput)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var applyID uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id FROM router_stage2_applies
		WHERE org_id = $1 AND router_id = $2 AND status = 'configured_unverified'
		ORDER BY created_at DESC LIMIT 1
		FOR UPDATE
	`, orgID, routerID).Scan(&applyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: no configuration is awaiting guest verification", ErrConflict)
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE router_stage2_applies
		SET status = 'ready', guest_verified_by = $2, guest_verification_method = $3,
		    guest_verified_at = NOW(), finished_at = COALESCE(finished_at, NOW())
		WHERE id = $1
	`, applyID, actor, method); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE routers SET provision_status = 'ready', stage_detail = $2,
			stage_updated_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, routerID, "Guest portal verification recorded ("+method+")"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO router_health (
			router_id, org_id, tunnel_online, api_ready, radius_ready,
			portal_ready, config_ready, verified_ready_at, updated_at
		) VALUES ($1,$2,true,true,true,true,true,NOW(),NOW())
		ON CONFLICT (router_id) DO UPDATE SET
			tunnel_online = true, api_ready = true, radius_ready = true,
			portal_ready = true, config_ready = true,
			verified_ready_at = NOW(), updated_at = NOW()
	`, routerID, orgID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) retainStage2Journal(ctx context.Context) {
	_, _ = s.pool.Exec(ctx, `
		DELETE FROM router_stage2_applies
		WHERE (status = 'ready' AND created_at < NOW() - INTERVAL '90 days')
		   OR (status IN ('failed', 'configured_unverified') AND created_at < NOW() - INTERVAL '180 days')
	`)
}

func (s *Service) degradeOfflineRouterHealth(ctx context.Context) {
	_, _ = s.pool.Exec(ctx, `
		UPDATE router_health h SET tunnel_online = false, api_ready = false,
			degraded_at = NOW(), updated_at = NOW()
		FROM routers r
		WHERE r.id = h.router_id AND r.status = 'offline'
		  AND (h.tunnel_online OR h.api_ready)
	`)
}
