package migrations

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/packages"
)

func TestPackageSiteHiddenOnOtherSiteRouter(t *testing.T) {
	admin := commerceAdmin(t)
	ctx := context.Background()
	name := "package_site_" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_test"
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	cfg := admin.Config().Copy()
	cfg.ConnConfig.Database = name
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		p.Close()
		if _, e := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); e != nil {
			t.Error(e)
		}
	}()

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
	apply := func(file string) error {
		t.Helper()
		script, e := FS.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		conn, e := p.Acquire(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer conn.Release()
		_, e = conn.Exec(ctx, string(script))
		if e != nil {
			_, _ = conn.Exec(ctx, "ROLLBACK")
		}
		return e
	}
	for _, file := range ups {
		if file >= "000057" {
			continue
		}
		if e := apply(file); e != nil {
			t.Fatalf("%s: %v", file, e)
		}
	}

	org, orgB := uuid.New(), uuid.New()
	siteA, siteB := uuid.New(), uuid.New()
	siteOther := uuid.New()
	routerA := uuid.New()
	openID, siteBID, siteAID := uuid.New(), uuid.New(), uuid.New()
	const slug = "site-a-gate"
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := p.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Org'),($2,'Other')`, org, orgB)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site A'),($3,$2,'Site B'),($4,$5,'Other site')`, siteA, org, siteB, siteOther, orgB)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Gate',$4,'site-a-nas')`, routerA, org, siteA, slug)
	exec(`INSERT INTO packages(id,org_id,name,price_kobo,duration_sec,rate_limit) VALUES($1,$2,'Everywhere',10000,3600,'1M/1M')`, openID, org)

	if e := apply("000057_package_site.up.sql"); e != nil {
		t.Fatal(e)
	}

	var siteNull bool
	var gotSlug string
	var routerSite uuid.UUID
	if e := p.QueryRow(ctx, `SELECT site_id IS NULL FROM packages WHERE id=$1`, openID).Scan(&siteNull); e != nil || !siteNull {
		t.Fatalf("existing package site_id null=%v err=%v", siteNull, e)
	}
	if e := p.QueryRow(ctx, `SELECT portal_slug, site_id FROM routers WHERE id=$1`, routerA).Scan(&gotSlug, &routerSite); e != nil || gotSlug != slug || routerSite != siteA {
		t.Fatalf("portal slug=%q site=%s err=%v", gotSlug, routerSite, e)
	}
	var siteSlugCols, redirects int
	if e := p.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='sites' AND column_name IN ('slug','portal_slug')`).Scan(&siteSlugCols); e != nil || siteSlugCols != 0 {
		t.Fatalf("sites slug columns=%d err=%v", siteSlugCols, e)
	}
	if e := p.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_name='portal_slug_redirects'`).Scan(&redirects); e != nil || redirects != 0 {
		t.Fatalf("portal_slug_redirects=%d err=%v", redirects, e)
	}
	var match string
	var validated bool
	var oldUnique int
	if e := p.QueryRow(ctx, `SELECT confmatchtype::text, convalidated FROM pg_constraint WHERE conname='packages_org_site_fkey'`).Scan(&match, &validated); e != nil || match != "s" || !validated {
		t.Fatalf("packages_org_site_fkey match=%s validated=%v err=%v", match, validated, e)
	}
	if e := p.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname='packages_org_id_name_service_type_key'`).Scan(&oldUnique); e != nil || oldUnique != 0 {
		t.Fatalf("old unique still present: %d %v", oldUnique, e)
	}

	exec(`INSERT INTO packages(id,org_id,site_id,name,price_kobo,duration_sec,rate_limit) VALUES($1,$2,$3,'Site B',12000,3600,'1M/1M')`, siteBID, org, siteB)
	exec(`INSERT INTO packages(id,org_id,site_id,name,price_kobo,duration_sec,rate_limit) VALUES($1,$2,$3,'Site A',11000,3600,'1M/1M')`, siteAID, org, siteA)
	crossed := uuid.New()
	_, err = p.Exec(ctx, `INSERT INTO packages(id,org_id,site_id,name,price_kobo,duration_sec,rate_limit) VALUES($1,$2,$3,'Cross',10000,3600,'1M/1M')`, crossed, org, siteOther)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" || pgErr.ConstraintName != "packages_org_site_fkey" {
		t.Fatalf("cross-org site_id: %v", err)
	}

	items, err := packages.NewService(p).ListActiveForOrg(ctx, org, routerSite)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, item := range items {
		seen[item.Name] = true
	}
	if !seen["Everywhere"] || !seen["Site A"] || seen["Site B"] || len(items) != 2 {
		t.Fatalf("router of site A saw %#v", seen)
	}

	exec(`DELETE FROM packages WHERE id=$1 OR id=$2`, siteAID, siteBID)
	if e := apply("000057_package_site.down.sql"); e != nil {
		t.Fatal(e)
	}
	var siteCol int
	if e := p.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='packages' AND column_name='site_id'`).Scan(&siteCol); e != nil || siteCol != 0 {
		t.Fatalf("packages.site_id after down=%d err=%v", siteCol, e)
	}
	if e := p.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname='packages_org_id_name_service_type_key'`).Scan(&oldUnique); e != nil || oldUnique != 1 {
		t.Fatalf("unique after down=%d err=%v", oldUnique, e)
	}
	if e := p.QueryRow(ctx, `SELECT portal_slug FROM routers WHERE id=$1`, routerA).Scan(&gotSlug); e != nil || gotSlug != slug {
		t.Fatalf("portal slug after down=%q err=%v", gotSlug, e)
	}
}
