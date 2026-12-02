package fleet

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// The portal posts credentials to this IP, so it must be the address the
// router really has. desired_network_config is stored even when the apply
// failed or is still waiting for the operator to paste it; only a completed
// apply (setup_completed_at) may name the gateway.
func TestRouterHotspotGatewayIPIgnoresUnappliedNetworkConfig(t *testing.T) {
	pool := nasTestPool(t)
	ctx := context.Background()
	org, site, router := uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Gateway fixture')`, org)
	exec(`INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Site')`, site, org)
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, desired_network_config)
		VALUES ($1, $2, $3, 'GW', $4, $5, '{"services":{"hotspot":true},"hotspot":{"gateway_cidr":"10.54.0.1/16"}}')`,
		router, org, site, router.String(), testNAS(router))
	s := NewService(pool, nil, nil, "", "", "", "", "")

	if got := s.RouterHotspotGatewayIP(ctx, router); got != "" {
		t.Fatalf("unapplied desired config must not name the gateway, got %q", got)
	}
	exec(`UPDATE routers SET setup_completed_at = NOW() WHERE id = $1`, router)
	if got := s.RouterHotspotGatewayIP(ctx, router); got != "10.54.0.1" {
		t.Fatalf("applied desired config: got %q", got)
	}
	exec(`UPDATE routers SET stage2_spec_applied = '{"services":[{"mode":"hotspot","enabled":true,"gateway_cidr":"10.20.3.1/24"}]}'::jsonb WHERE id = $1`, router)
	if got := s.RouterHotspotGatewayIP(ctx, router); got != "10.20.3.1" {
		t.Fatalf("applied Configuration wins: got %q", got)
	}
}
