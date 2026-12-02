package fleet

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

// A site's router set changing must re-scope its voucher grants' NAS check.
func TestRouterSetChangesEnqueueSiteNASRefresh(t *testing.T) {
	pool := nasTestPool(t)
	ctx := context.Background()
	org, site, user := uuid.New(), uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'Site NAS fixture')`, org); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Site')`, site, org); err != nil {
		t.Fatal(err)
	}
	refreshes := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE org_id=$1 AND event_type='radius_site_nas_refresh' AND payload->>'site_id'=$2 AND status='pending'`, org, site.String()).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	s := NewService(pool, nil, nil, "", "", "", "", "")
	r, err := s.CreateRouter(ctx, org, user, auth.RoleOwner, CreateRouterRequest{SiteID: site, Name: "AP", PortalSlug: "sn-" + site.String()[:8]})
	if err != nil {
		t.Fatal(err)
	}
	if refreshes() != 1 {
		t.Fatalf("create: %d refreshes", refreshes())
	}
	name := "AP renamed"
	if _, err := s.PatchRouter(ctx, org, r.ID, user, auth.RoleOwner, PatchRouterRequest{Name: &name}); err != nil {
		t.Fatal(err)
	}
	if refreshes() != 1 {
		t.Fatal("a rename must not refresh the site")
	}
	disabled := "disabled"
	if _, err := s.PatchRouter(ctx, org, r.ID, user, auth.RoleOwner, PatchRouterRequest{Status: &disabled}); err != nil {
		t.Fatal(err)
	}
	if refreshes() != 2 {
		t.Fatalf("disable: %d refreshes", refreshes())
	}
	enabled := "pending"
	if _, err := s.PatchRouter(ctx, org, r.ID, user, auth.RoleOwner, PatchRouterRequest{Status: &enabled}); err != nil {
		t.Fatal(err)
	}
	if refreshes() != 3 {
		t.Fatalf("re-enable: %d refreshes", refreshes())
	}
	if err := s.DeleteRouter(ctx, org, r.ID, user, auth.RoleOwner); err != nil {
		t.Fatal(err)
	}
	if refreshes() != 4 {
		t.Fatalf("delete: %d refreshes", refreshes())
	}
}
