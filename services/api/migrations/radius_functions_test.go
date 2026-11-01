package migrations

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRadiusSiteAuthorizeShadow(t *testing.T) {
	admin := commerceAdmin(t)
	ctx := context.Background()
	name := "radius_fn_" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_test"
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	cfg := admin.Config().Copy()
	cfg.ConnConfig.Database = name
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	nobody := "radius_fn_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP ROLE IF EXISTS "+pgx.Identifier{nobody}.Sanitize())
	})
	defer func() {
		p.Close()
		if _, e := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); e != nil {
			t.Error(e)
		}
	}()

	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := p.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`DO $$ BEGIN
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
	END $$`)
	exec(`DO $$ BEGIN
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '` + nobody + `') THEN
			CREATE ROLE ` + pgx.Identifier{nobody}.Sanitize() + ` NOLOGIN;
		END IF;
	END $$`)

	files, err := FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var ups []string
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".up.sql") {
			ups = append(ups, f.Name())
		}
	}
	sort.Strings(ups)
	for _, file := range ups {
		script, e := FS.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		conn, e := p.Acquire(ctx)
		if e != nil {
			t.Fatal(e)
		}
		_, e = conn.Exec(ctx, string(script))
		conn.Release()
		if e != nil {
			t.Fatalf("%s: %v", file, e)
		}
	}
	exec(`DO $$ DECLARE r record; BEGIN
		FOR r IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' LOOP
			EXECUTE format('ALTER TABLE public.%I OWNER TO syntropy_migrate', r.tablename);
		END LOOP;
	END $$`)

	liveOrg := uuid.MustParse("506a3ec4-2337-492c-9897-8a0d213bace8")
	liveRouter := uuid.MustParse("bbccb1b3-ad51-463b-a6bc-3fec691eb21b")
	orgA, orgB := uuid.New(), uuid.New()
	siteA, siteB := uuid.New(), uuid.New()
	routerA, routerSibling, routerB := uuid.New(), uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{orgA, orgB} {
		if id == liveOrg {
			t.Fatal("fixture collided with the live organization")
		}
	}
	for _, id := range []uuid.UUID{routerA, routerSibling, routerB} {
		if id == liveRouter {
			t.Fatal("fixture collided with the live router")
		}
	}
	const (
		nasA        = "syn-bbccb1b3ad5"
		nasSibling  = "syn-ddddddddddd"
		nasB        = "syn-aaaaaaaaaaa"
		nasTwelve   = "syn-bbccb1b3ad51"
		userA       = "e_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		userSibling = "e_bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		userB       = "p_cccccccccccccccccccccccccccccccc"
	)
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Radius Fn A'), ($2, 'Radius Fn B')`, orgA, orgB)
	exec(`INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Site A'), ($3, $4, 'Site B')`, siteA, orgA, siteB, orgB)
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, wg_allowed_ip, status)
		VALUES ($1, $2, $3, 'Gate', 'rada-gate', $4, '10.0.0.2', 'online')`, routerA, orgA, siteA, nasA)
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, wg_allowed_ip, status)
		VALUES ($1, $2, $3, 'Sibling', 'rada-sib', $4, '10.0.0.4', 'online')`, routerSibling, orgA, siteA, nasSibling)
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, wg_allowed_ip, status)
		VALUES ($1, $2, $3, 'Other', 'radb-gate', $4, '10.0.0.3', 'online')`, routerB, orgB, siteB, nasB)
	insertEnt := func(router, site uuid.UUID, org uuid.UUID, user string) {
		t.Helper()
		exec(`INSERT INTO entitlements (
			id, org_id, router_id, site_id, source, package_snapshot, starts_at, expires_at, status, radius_username
		) VALUES ($1, $2, $3, $4, 'admin', '{}', now(), now() + interval '1 day', 'active', $5)`,
			uuid.New(), org, router, site, user)
	}
	insertEnt(routerA, siteA, orgA, userA)
	insertEnt(routerSibling, siteA, orgA, userSibling)
	insertEnt(routerB, siteB, orgB, userB)
	exec(`INSERT INTO nas (nasname, shortname, secret, org_id, router_id) VALUES
		('0.0.0.0/0', 'syntropy-cgnat', 'catch-all-secret', NULL, NULL),
		('10.0.0.2', $1, 'tier-a-secret', $2, $3),
		('10.0.0.4', $4, 'sib-secret', $2, $5),
		('10.0.0.3', $6, 'org-b-secret', $7, $8)`,
		nasA, orgA, routerA, nasSibling, routerSibling, nasB, orgB, routerB)

	mustBool := func(q string, args ...any) bool {
		t.Helper()
		var v bool
		if e := p.QueryRow(ctx, q, args...).Scan(&v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	if !mustBool(`SELECT syntropy_site_authorize($1, $2, $3::inet)`, userA, nasA, "10.0.0.2") {
		t.Fatal("tunnel source on the same org NAS must authorize")
	}
	if !mustBool(`SELECT syntropy_site_authorize($1, $2, $3::inet)`, userA, nasSibling, "10.0.0.4") {
		t.Fatal("same-site NAS on the entitlement org must authorize")
	}
	if mustBool(`SELECT syntropy_site_authorize($1, $2, $3::inet)`, userA, nasB, "10.0.0.2") {
		t.Fatal("another org NAS must not authorize this username from the first org tunnel")
	}
	if !mustBool(`SELECT syntropy_site_authorize($1, $2, $3::inet)`, userA, nasA, "192.0.2.55") {
		t.Fatal("legacy arm must stay true while the catch-all row exists")
	}
	if !mustBool(`SELECT syntropy_site_authorize($1, $2, $3::inet)`, userA, nasA, "102.0.2.8") {
		t.Fatal("legacy arm must stay true for a CGNAT source while the catch-all row exists")
	}
	if mustBool(`SELECT syntropy_site_authorize($1, $2, $3::inet)`, userA, nasTwelve, "10.0.0.2") {
		t.Fatal("12-digit NAS identifier must not authorize")
	}
	if got := mustInt(t, p, ctx, `SELECT count(*) FROM radius_client_seen`); got != 0 {
		t.Fatalf("syntropy_site_authorize wrote radius_client_seen rows: %d", got)
	}
	if mustBool(`SELECT syntropy_coa_secret($1) IS NOT NULL`, "10.0.0.2") {
		t.Fatal("coa secret must stay null before a seen row exists")
	}

	exec(`DELETE FROM nas WHERE shortname = $1`, nasA)
	if mustBool(`SELECT syntropy_note_client_seen($1, $2::inet)`, nasA, "10.0.0.2") {
		t.Fatal("note_client_seen must write nothing before the tier-A nas row exists")
	}
	if got := mustInt(t, p, ctx, `SELECT count(*) FROM radius_client_seen`); got != 0 {
		t.Fatalf("radius_client_seen rows before tier-A nas: %d", got)
	}
	exec(`INSERT INTO nas (nasname, shortname, secret, org_id, router_id) VALUES ('10.0.0.2', $1, 'tier-a-secret', $2, $3)`, nasA, orgA, routerA)
	if !mustBool(`SELECT syntropy_note_client_seen($1, $2::inet)`, nasA, "10.0.0.2") {
		t.Fatal("Access-Accept observation from 10.0.0.0/24 with an 11-hex NAS must insert radius_client_seen")
	}
	if got := mustInt(t, p, ctx, `SELECT count(*) FROM radius_client_seen`); got != 1 {
		t.Fatalf("radius_client_seen rows = %d, want 1", got)
	}
	if !mustBool(`SELECT syntropy_coa_secret($1) = secret FROM nas WHERE shortname = $2`, "10.0.0.2", nasA) {
		t.Fatal("coa secret must return the tier-A secret after the seen row matches")
	}
	exec(`UPDATE radius_client_seen SET src = '10.9.9.9' WHERE nas_identifier = $1`, nasA)
	if mustBool(`SELECT syntropy_coa_secret($1) IS NOT NULL`, "10.0.0.2") {
		t.Fatal("coa secret must be null when the seen source is not the nas address")
	}
	exec(`UPDATE radius_client_seen SET src = '10.0.0.2' WHERE nas_identifier = $1`, nasA)
	if mustBool(`SELECT syntropy_coa_secret('0.0.0.0/0') IS NOT NULL`) {
		t.Fatal("coa secret must be null for the catch-all nasname")
	}
	if mustBool(`SELECT syntropy_note_client_seen($1, $2::inet)`, nasTwelve, "10.0.0.2") {
		t.Fatal("12-digit NAS identifier must not insert radius_client_seen")
	}
	if !mustBool(`SELECT syntropy_site_authorize($1, $2, $3::inet)`, userA, nasA, "10.0.0.2") {
		t.Fatal("authorize after the observation must still succeed")
	}
	if got := mustInt(t, p, ctx, `SELECT count(*) FROM radius_client_seen`); got != 1 {
		t.Fatalf("syntropy_site_authorize changed radius_client_seen: %d", got)
	}

	open := func(user, id string) {
		t.Helper()
		exec(`INSERT INTO radacct (acctsessionid, acctuniqueid, username, nasipaddress, acctstarttime)
			VALUES ($1, $2, $3, '192.0.2.55', now())`, id, id, user)
	}
	open(userA, "acct-a")
	open(userSibling, "acct-sib")
	open(userB, "acct-b")
	if !mustBool(`SELECT syntropy_accounting_on_specific('10.0.0.2'::inet)`) {
		t.Fatal("specific accounting-on must report the tunnel router handled")
	}
	if mustInt(t, p, ctx, `SELECT count(*) FROM radacct WHERE username = $1 AND acctstoptime IS NULL`, userA) != 0 {
		t.Fatal("specific accounting-on must close the tunnel router's entitlement")
	}
	if mustInt(t, p, ctx, `SELECT count(*) FROM radacct WHERE username = $1 AND acctstoptime IS NULL`, userSibling) != 1 {
		t.Fatal("specific accounting-on must leave the sibling router open")
	}
	if mustInt(t, p, ctx, `SELECT count(*) FROM radacct WHERE username = $1 AND acctstoptime IS NULL`, userB) != 1 {
		t.Fatal("specific accounting-on must leave the other org open")
	}
	exec(`UPDATE radacct SET acctstoptime = NULL, acctterminatecause = NULL WHERE username = $1`, userA)
	if !mustBool(`SELECT syntropy_accounting_on_legacy($1)`, nasA) {
		t.Fatal("legacy accounting-on must run while the catch-all row exists")
	}
	if mustInt(t, p, ctx, `SELECT count(*) FROM radacct WHERE username = $1 AND acctstoptime IS NULL`, userA) != 0 ||
		mustInt(t, p, ctx, `SELECT count(*) FROM radacct WHERE username = $1 AND acctstoptime IS NULL`, userSibling) != 0 {
		t.Fatal("legacy accounting-on must close the NAS site")
	}
	if mustInt(t, p, ctx, `SELECT count(*) FROM radacct WHERE username = $1 AND acctstoptime IS NULL`, userB) != 1 {
		t.Fatal("legacy accounting-on must leave the other org open")
	}
	exec(`UPDATE radacct SET acctstoptime = NULL, acctterminatecause = NULL WHERE username = $1`, userA)
	if mustBool(`SELECT syntropy_accounting_on_legacy($1)`, nasTwelve) {
		t.Fatal("12-digit NAS identifier must not run legacy accounting-on")
	}
	if mustInt(t, p, ctx, `SELECT count(*) FROM radacct WHERE username = $1 AND acctstoptime IS NULL`, userA) != 1 {
		t.Fatal("12-digit legacy accounting-on must close nothing")
	}

	if !mustBool(`SELECT syntropy_radius_client('10.0.0.2'::inet) = secret FROM nas WHERE shortname = $1`, nasA) {
		t.Fatal("radius_client must return the tier-A secret")
	}
	if !mustBool(`SELECT syntropy_radius_client('10.0.0.2'::inet) IS DISTINCT FROM secret FROM nas WHERE nasname = '0.0.0.0/0'`) {
		t.Fatal("radius_client must not return the catch-all secret")
	}
	if !mustBool(`SELECT syntropy_radius_client('203.0.113.9'::inet) IS NULL`) {
		t.Fatal("unknown source must not return a client secret")
	}

	exec(`UPDATE routers SET status = 'disabled' WHERE id = $1`, routerA)
	if mustBool(`SELECT syntropy_site_authorize($1, $2, $3::inet)`, userA, nasA, "10.0.0.2") {
		t.Fatal("disabled router must not authorize")
	}
	if !mustBool(`SELECT syntropy_radius_client('10.0.0.2'::inet) IS NULL`) {
		t.Fatal("disabled router must not return a client secret")
	}
	exec(`UPDATE routers SET status = 'online' WHERE id = $1`, routerA)

	exec(`UPDATE organizations SET status = 'suspended' WHERE id = $1`, orgA)
	if mustBool(`SELECT syntropy_site_authorize($1, $2, $3::inet)`, userA, nasA, "10.0.0.2") {
		t.Fatal("suspended fixture org must not authorize")
	}
	if !mustBool(`SELECT syntropy_radius_client('10.0.0.2'::inet) IS NULL`) {
		t.Fatal("suspended fixture org must not return a client secret")
	}
	exec(`UPDATE organizations SET status = 'active' WHERE id = $1`, orgA)

	exec(`DELETE FROM nas WHERE nasname = '0.0.0.0/0'`)
	if mustBool(`SELECT syntropy_site_authorize($1, $2, $3::inet)`, userA, nasA, "192.0.2.55") {
		t.Fatal("legacy arm must be false once the catch-all row is gone")
	}
	if !mustBool(`SELECT syntropy_site_authorize($1, $2, $3::inet)`, userA, nasA, "10.0.0.2") {
		t.Fatal("tunnel arm must stay true without the catch-all row")
	}
	if mustBool(`SELECT syntropy_accounting_on_legacy($1)`, nasA) {
		t.Fatal("legacy accounting-on must not run without the catch-all row")
	}
	if mustInt(t, p, ctx, `SELECT count(*) FROM radacct WHERE username = $1 AND acctstoptime IS NULL`, userA) != 1 {
		t.Fatal("legacy accounting-on without the catch-all must close nothing")
	}

	execOK := func(role, signature string, want bool) {
		t.Helper()
		if mustBool(`SELECT has_function_privilege($1, $2, 'EXECUTE')`, role, signature) != want {
			t.Fatalf("EXECUTE %s for %s = %v", signature, role, !want)
		}
	}
	execOK("syntropy_radius", "syntropy_site_authorize(text,text,inet)", true)
	execOK("syntropy_radius", "syntropy_note_client_seen(text,inet)", true)
	execOK("syntropy_radius", "syntropy_radius_client(inet)", true)
	execOK("syntropy_radius", "syntropy_accounting_on_specific(inet)", true)
	execOK("syntropy_radius", "syntropy_accounting_on_legacy(text)", true)
	execOK("syntropy_radius", "syntropy_coa_secret(text)", false)
	execOK("syntropy_worker", "syntropy_coa_secret(text)", true)
	execOK("syntropy_worker", "syntropy_site_authorize(text,text,inet)", false)
	execOK("syntropy_worker", "syntropy_radius_client(inet)", false)
	execOK("syntropy_worker", "syntropy_note_client_seen(text,inet)", false)
	execOK("syntropy_app", "syntropy_coa_secret(text)", false)
	execOK("syntropy_app", "syntropy_site_authorize(text,text,inet)", false)
	execOK("syntropy_app", "syntropy_radius_client(inet)", false)
	execOK(nobody, "syntropy_site_authorize(text,text,inet)", false)
	execOK(nobody, "syntropy_coa_secret(text)", false)
	if mustBool(`SELECT has_table_privilege('syntropy_radius', 'radius_client_seen', 'SELECT')`) {
		t.Fatal("syntropy_radius must not select radius_client_seen")
	}
	var acl string
	if e := p.QueryRow(ctx, `SELECT COALESCE(proacl::text, '') FROM pg_proc WHERE proname = 'syntropy_radius_client'`).Scan(&acl); e != nil {
		t.Fatal(e)
	}
	if acl == "" || publicExecute.MatchString(acl) {
		t.Fatal("syntropy_radius_client is still executable by public")
	}

	down, e := FS.ReadFile("000060_radius_functions.down.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.Exec(ctx, string(down)); e != nil {
		t.Fatal(e)
	}
	if !mustBool(`SELECT to_regprocedure('public.syntropy_site_authorize(text,text,inet)') IS NULL`) {
		t.Fatal("down migration left syntropy_site_authorize")
	}
	if !mustBool(`SELECT to_regclass('public.radius_client_seen') IS NULL`) {
		t.Fatal("down migration left radius_client_seen")
	}
}

var publicExecute = regexp.MustCompile(`(^|[{,])=X`)

func mustInt(t *testing.T, p *pgxpool.Pool, ctx context.Context, q string, args ...any) int {
	t.Helper()
	var n int
	if err := p.QueryRow(ctx, q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
