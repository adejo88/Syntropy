package fleet

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/migrations"
)

const liveRouterID = "bbccb1b3-ad51-463b-a6bc-3fec691eb21b"

func TestUpsertTierANASRejectsBadIdentity(t *testing.T) {
	s := NewService(nil, nil, nil, "", "", "", "", "")
	orgID, routerID := uuid.New(), uuid.New()
	if err := s.upsertTierANAS(context.Background(), nil, orgID, routerID, "10.0.0.7", "syn-bbccb1b3ad51", "org-fixture"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("12-hex NAS identifier must be rejected, got %v", err)
	}
	if err := s.upsertTierANAS(context.Background(), nil, orgID, routerID, "0.0.0.0/0", "syn-aaaaaaaaaaa", "org-fixture"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("catch-all nasname must be rejected, got %v", err)
	}
	if err := s.upsertTierANAS(context.Background(), nil, orgID, routerID, "10.0.0.7/32", "syntropy-cgnat", "org-fixture"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("catch-all shortname must be rejected, got %v", err)
	}
}

func TestUpsertPlatformNASRejectsOrgSecret(t *testing.T) {
	s := NewService(nil, nil, nil, "", "", "", "", "").WithRadiusSecret("plat-fixture")
	err := s.upsertPlatformNAS(context.Background(), nil, "org-fixture-not-platform")
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("org secret must not be written onto the catch-all, got %v", err)
	}
}

func TestTierANASRowLeavesCatchAll(t *testing.T) {
	pool := nasTestPool(t)
	ctx := context.Background()
	orgID := uuid.New()
	routerID := uuid.New()
	if orgID.String() == liveOrgID || routerID.String() == liveRouterID {
		t.Fatal("fixture collided with the live org or router")
	}
	const peer = "10.0.0.7"
	if peer == "10.0.0.2" {
		t.Fatal("fixture peer must not be the live router")
	}
	nasID := testNAS(routerID)
	if !tierANASShortRe.MatchString(nasID) {
		t.Fatalf("fixture NAS %q is not 11 hex", nasID)
	}
	const (
		platformSecret = "plat-fixture"
		orgSecret      = "tier-a-org-fixture"
	)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Tier A fixture')`, orgID)
	exec(`INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Site')`, uuid.New(), orgID)
	var siteID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM sites WHERE org_id = $1`, orgID).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, wg_allowed_ip, status)
		VALUES ($1, $2, $3, 'Peer', $4, $5, $6, 'pending')`,
		routerID, orgID, siteID, routerID.String(), nasID, peer)

	s := NewService(pool, nil, nil, "", "", "", "", "").WithRadiusSecret(platformSecret)
	if err := s.EnsurePlatformNAS(ctx); err != nil {
		t.Fatal(err)
	}
	if !nasSecretIs(t, pool, platformNASName, platformSecret) {
		t.Fatal("catch-all was not seeded with the platform secret")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := s.upsertTierANAS(ctx, tx, orgID, routerID, peer+"/32", nasID, orgSecret); err != nil {
		t.Fatal(err)
	}
	if err := s.upsertTierANAS(ctx, tx, orgID, routerID, peer, nasID, orgSecret); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	var (
		nasname, short string
		sameOrg        bool
		rows           int
	)
	if err := pool.QueryRow(ctx, `
		SELECT nasname, shortname,
		       secret = $2 AND org_id = $3 AND router_id = $4,
		       count(*) OVER ()
		FROM nas WHERE shortname = $1
	`, nasID, orgSecret, orgID, routerID).Scan(&nasname, &short, &sameOrg, &rows); err != nil {
		t.Fatal(err)
	}
	if nasname != peer || short != nasID || !sameOrg || rows != 1 {
		t.Fatalf("tier A row nasname=%s short=%s match=%v rows=%d", nasname, short, sameOrg, rows)
	}
	if strings.Contains(nasname, "/") {
		t.Fatal("tier A nasname must not include a mask")
	}
	if !nasSecretIs(t, pool, platformNASName, platformSecret) {
		t.Fatal("tier A insert changed the catch-all secret")
	}
	var seen int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM radius_client_seen WHERE nas_identifier = $1`, nasID).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if seen != 0 {
		t.Fatal("tier A insert must not write radius_client_seen")
	}
	var live int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM nas WHERE nasname = '10.0.0.2' OR router_id = $1`, liveRouterID).Scan(&live); err != nil {
		t.Fatal(err)
	}
	if live != 0 {
		t.Fatal("fixture wrote a row for the live router")
	}
}

func TestSecondOrgEnrollKeepsCatchAllSecret(t *testing.T) {
	pool := nasTestPool(t)
	ctx := context.Background()
	const platformSecret = "platform-secret-fixture" // 16+ chars; a new script must still use the org secret
	orgA, orgB := uuid.New(), uuid.New()
	routerA, routerB := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{orgA, orgB} {
		if id.String() == liveOrgID {
			t.Fatal("fixture collided with the live organization")
		}
	}
	for _, id := range []uuid.UUID{routerA, routerB} {
		if id.String() == liveRouterID {
			t.Fatal("fixture collided with the live router")
		}
	}
	const peerA, peerB = "10.0.0.17", "10.0.0.18"
	if peerA == "10.0.0.2" || peerB == "10.0.0.2" {
		t.Fatal("fixture peer must not be the live router")
	}
	plainA := bytesRepeat(0x31, 32)
	plainB := bytesRepeat(0x32, 32)
	master := bytesRepeat(0x07, 32)
	provider, err := kms.NewLocalProvider(master, "test-key", 1)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Enroll A'), ($2, 'Enroll B')`, orgA, orgB)
	sealOrgRadius(t, pool, provider, orgA, plainA)
	sealOrgRadius(t, pool, provider, orgB, plainB)
	siteA, siteB := uuid.New(), uuid.New()
	exec(`INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Site'), ($3, $4, 'Site')`, siteA, orgA, siteB, orgB)
	nasA, nasB := testNAS(routerA), testNAS(routerB)
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, wg_allowed_ip)
		VALUES ($1, $2, $3, 'A', $4, $5, $6)`, routerA, orgA, siteA, routerA.String(), nasA, peerA)
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, wg_allowed_ip)
		VALUES ($1, $2, $3, 'B', $4, $5, $6)`, routerB, orgB, siteB, routerB.String(), nasB, peerB)
	tokenA, tokenB := "enroll-token-a-"+orgA.String(), "enroll-token-b-"+orgB.String()
	// allowed_ip is unique fleet-wide. A rerun must not keep a previous fixture peer.
	exec(`DELETE FROM wg_peers WHERE host(allowed_ip) IN ($1, $2)`, peerA, peerB)
	exec(`INSERT INTO enrollment_tokens (router_id, token_hash, expires_at) VALUES ($1, $2, now() + interval '10 minutes')`, routerA, hashEnrollToken(tokenA))
	exec(`INSERT INTO enrollment_tokens (router_id, token_hash, expires_at) VALUES ($1, $2, now() + interval '10 minutes')`, routerB, hashEnrollToken(tokenB))

	hubKey := base64.StdEncoding.EncodeToString(bytesRepeat(0x11, 32))
	// Enroll now registers the hub peer before the commit, so a hub is required.
	hub := newFakeHub(t, hubKey)
	s := NewService(pool, provider, hub.client(), "127.0.0.1", "127.0.0.1:51820", hubKey, "portal.test", "http://127.0.0.1").
		WithRadiusSecret(platformSecret)
	if err := s.EnsurePlatformNAS(ctx); err != nil {
		t.Fatal(err)
	}
	if !nasSecretIs(t, pool, platformNASName, platformSecret) {
		t.Fatal("catch-all was not seeded with the platform secret")
	}

	respA := enrollFixture(t, pool, s, tokenA, nasA, orgA)
	respB := enrollFixture(t, pool, s, tokenB, nasB, orgB)
	encodedA := base64.RawURLEncoding.EncodeToString(plainA)
	encodedB := base64.RawURLEncoding.EncodeToString(plainB)
	if strings.Contains(respA, "radius_secret=") || strings.Contains(respB, "radius_secret=") {
		t.Fatal("enroll response must not carry radius_secret; stage 2 pushes it over the tunnel")
	}
	if strings.Contains(respA, "radius_host=") || strings.Contains(respB, "radius_host=") {
		t.Fatal("enroll response must not carry radius_host in the stage-1 lifeline")
	}
	if strings.Contains(respA, encodedA) || strings.Contains(respB, encodedB) || strings.Contains(respA, platformSecret) || strings.Contains(respB, platformSecret) {
		t.Fatal("org or platform RADIUS secret must not appear in the enroll response")
	}
	if !strings.Contains(respA, "edge_user=") || !strings.Contains(respA, "tunnel_ip=") {
		t.Fatal("enroll response must still carry lifeline tunnel and edge-user fields")
	}
	if !nasSecretIs(t, pool, peerA, encodedA) || !nasSecretIs(t, pool, peerB, encodedB) {
		t.Fatal("tier A nas row is not the org secret")
	}
	if !nasSecretIs(t, pool, platformNASName, platformSecret) {
		t.Fatal("second org enroll changed the catch-all secret")
	}
	var leaked int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM nas
		WHERE nasname = '0.0.0.0/0' AND secret IN ($1, $2)
	`, encodedA, encodedB).Scan(&leaked); err != nil {
		t.Fatal(err)
	}
	if leaked != 0 {
		t.Fatal("catch-all secret matches an org secret")
	}
	var catchAlls int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM nas WHERE nasname = '0.0.0.0/0'`).Scan(&catchAlls); err != nil {
		t.Fatal(err)
	}
	if catchAlls != 1 {
		t.Fatalf("catch-all rows = %d", catchAlls)
	}
}

func enrollFixture(t *testing.T, pool *pgxpool.Pool, s *Service, token, nasID string, orgID uuid.UUID) string {
	t.Helper()
	resp, err := s.EnrollEdge(context.Background(), EnrollRequest{
		Token: token, UUID: nasID, PubKey: enrollPubKey(t),
	})
	if err != nil {
		var reason string
		_ = pool.QueryRow(context.Background(), `
			SELECT metadata->>'reason' FROM audit_logs
			WHERE action = 'router.enroll.rejected' AND org_id = $1
			ORDER BY created_at DESC LIMIT 1
		`, orgID).Scan(&reason)
		t.Fatalf("enroll: %v audit=%s", err, reason)
	}
	if resp == "" {
		t.Fatal("empty enroll response")
	}
	return resp
}

func enrollPubKey(t *testing.T) string {
	t.Helper()
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b[:])
}

func sealOrgRadius(t *testing.T, pool *pgxpool.Pool, provider *kms.LocalProvider, orgID uuid.UUID, plain []byte) {
	t.Helper()
	env, err := provider.Encrypt(plain, kms.AAD(orgID, kms.PurposeRadiusSecret))
	if err != nil {
		t.Fatal(err)
	}
	tag, err := pool.Exec(context.Background(), `
		UPDATE organizations SET
			radius_secret_ciphertext = $2,
			radius_secret_dek_wrapped = $3,
			radius_secret_kms_key_id = $4,
			radius_secret_key_version = $5
		WHERE id = $1 AND id <> '506a3ec4-2337-492c-9897-8a0d213bace8'::uuid
	`, orgID, env.Ciphertext, env.DEKWrapped, env.KeyID, env.KeyVersion)
	if err != nil {
		t.Fatal(err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("sealed %d org rows", tag.RowsAffected())
	}
}

func nasSecretIs(t *testing.T, pool *pgxpool.Pool, nasname, want string) bool {
	t.Helper()
	var ok bool
	err := pool.QueryRow(context.Background(), `
		SELECT secret = $2 FROM nas WHERE nasname = $1 ORDER BY id DESC LIMIT 1
	`, nasname, want).Scan(&ok)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func bytesRepeat(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}

var (
	nasSchemaOnce sync.Once
	nasSchemaErr  error
)

func nasTestPool(t *testing.T) *pgxpool.Pool {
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
	nasSchemaOnce.Do(func() {
		nasSchemaErr = prepareNASSchema(dsn)
	})
	if nasSchemaErr != nil {
		t.Fatal(nasSchemaErr)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func prepareNASSchema(dsn string) error {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `
		DO $$ BEGIN
			IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_migrate') THEN
				CREATE ROLE syntropy_migrate NOLOGIN;
			END IF;
			IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
				CREATE ROLE syntropy_app NOLOGIN;
			END IF;
			IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
				CREATE ROLE syntropy_worker NOLOGIN;
			END IF;
			IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_radius') THEN
				CREATE ROLE syntropy_radius NOLOGIN;
			END IF;
		END $$
	`); err != nil {
		return err
	}
	if err := db.RunMigrations(dsn, migrations.FS, "."); err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		DO $$ DECLARE r record; BEGIN
			FOR r IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' LOOP
				EXECUTE format('ALTER TABLE public.%I OWNER TO syntropy_migrate', r.tablename);
			END LOOP;
		END $$
	`)
	return err
}
