package fleet

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

const liveOrgID = "506a3ec4-2337-492c-9897-8a0d213bace8"

func statusDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("CUSTOMER_ACCOUNTS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CUSTOMER_ACCOUNTS_TEST_DATABASE_URL must name a disposable migrated test database")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("refusing non-test database")
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func setOrgStatus(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, status string) {
	t.Helper()
	if id.String() == liveOrgID {
		t.Fatal("refusing to update the live organization")
	}
	tag, err := pool.Exec(context.Background(), `
		UPDATE organizations SET status = $2
		WHERE id = $1 AND id <> '506a3ec4-2337-492c-9897-8a0d213bace8'::uuid
	`, id, status)
	if err != nil {
		t.Fatal(err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("status update affected %d rows", tag.RowsAffected())
	}
}

func nasDigest(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var digest string
	err := pool.QueryRow(context.Background(), `
		SELECT md5(secret) FROM nas WHERE shortname = 'syntropy-cgnat' ORDER BY id LIMIT 1
	`).Scan(&digest)
	if errors.Is(err, pgx.ErrNoRows) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

func TestInactiveOrgPortalAndEnroll(t *testing.T) {
	pool := statusDB(t)
	ctx := context.Background()
	orgA, orgB := uuid.New(), uuid.New()
	if orgA.String() == liveOrgID || orgB.String() == liveOrgID {
		t.Fatal("fixture collided with the live organization")
	}
	siteA, siteB := uuid.New(), uuid.New()
	routerA, routerB := uuid.New(), uuid.New()
	slugA, slugB := routerA.String(), routerB.String()
	nasA, nasB := testNAS(routerA), testNAS(routerB)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Status A'),($2,'Status B')`, orgA, orgB)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site'),($3,$4,'Site')`, siteA, orgA, siteB, orgB)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Router',$4,$5)`, routerA, orgA, siteA, slugA, nasA)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Router',$4,$5)`, routerB, orgB, siteB, slugB, nasB)

	s := NewService(pool, nil, nil, "", "", "", "", "")
	if _, _, err := s.ResolveRouterBySlug(ctx, slugA); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ResolveRouterBySlug(ctx, slugB); err != nil {
		t.Fatal(err)
	}

	raw := "enroll-fixture-token"
	exec(`INSERT INTO enrollment_tokens(router_id, token_hash, expires_at) VALUES($1,$2,now()+interval '10 minutes')`, routerA, hashEnrollToken(raw))
	beforeNAS := nasDigest(t, pool)

	for _, status := range []string{"suspended", "deleted"} {
		setOrgStatus(t, pool, orgA, status)
		if _, _, err := s.ResolveRouterBySlug(ctx, slugA); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s resolve: %v", status, err)
		}
		if _, _, err := s.ResolveRouterBySlug(ctx, slugB); err != nil {
			t.Fatalf("other org resolve: %v", err)
		}
		if _, err := s.Bootstrap(ctx, orgA, routerA, uuid.New(), auth.RoleOwner, BootstrapOptions{}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("%s bootstrap: %v", status, err)
		}
		if _, err := s.IssueEnrollToken(ctx, orgA, routerA); !errors.Is(err, ErrForbidden) {
			t.Fatalf("%s issue: %v", status, err)
		}
		_, err := s.EnrollEdge(ctx, EnrollRequest{Token: raw, UUID: nasA, PubKey: "not-a-key"})
		var rej EnrollRejection
		if !errors.As(err, &rej) || rej.Reason != "ENROLL_REJECTED" || !errors.Is(err, ErrEnrollRejected) {
			t.Fatalf("%s enroll: %v reason=%s", status, err, rej.Reason)
		}
		if strings.Contains(rej.Reason, "ORG_NOT_ACTIVE") {
			t.Fatal("enroll client reason must stay generic")
		}
		var meta string
		var consumed bool
		if err := pool.QueryRow(ctx, `
			SELECT metadata->>'reason' FROM audit_logs
			WHERE action = 'router.enroll.rejected' AND org_id = $1
			ORDER BY created_at DESC LIMIT 1
		`, orgA).Scan(&meta); err != nil || meta != "organization not active" {
			t.Fatalf("enroll audit %q err=%v", meta, err)
		}
		if err := pool.QueryRow(ctx, `
			SELECT consumed_at IS NOT NULL FROM enrollment_tokens WHERE router_id = $1 AND token_hash = $2
		`, routerA, hashEnrollToken(raw)).Scan(&consumed); err != nil || consumed {
			t.Fatalf("token consumed=%v err=%v", consumed, err)
		}
	}
	if nasDigest(t, pool) != beforeNAS {
		t.Fatal("portal status check changed the platform NAS")
	}
	var minted int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM enrollment_tokens WHERE router_id = $1 AND token_hash <> $2`, routerA, hashEnrollToken(raw)).Scan(&minted); err != nil || minted != 0 {
		t.Fatalf("issued %d tokens err=%v", minted, err)
	}
}
