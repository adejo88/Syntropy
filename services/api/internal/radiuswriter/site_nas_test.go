package radiuswriter

import (
	"context"
	"regexp"
	"testing"

	"github.com/google/uuid"
)

func TestSiteNASCheck(t *testing.T) {
	if op, v, ok := SiteNASCheck(nil); ok || op != "" || v != "" {
		t.Fatal("no NAS, no check row")
	}
	if op, v, ok := SiteNASCheck([]string{"syn-aaaaaaaaaaa"}); !ok || op != "==" || v != "syn-aaaaaaaaaaa" {
		t.Fatalf("one router keeps the exact match: %s %s", op, v)
	}
	op, v, ok := SiteNASCheck([]string{"syn-bbbbbbbbbbb", "syn-aaaaaaaaaaa", "syn-bbbbbbbbbbb", " "})
	if !ok || op != "=~" || v != "^(syn-aaaaaaaaaaa|syn-bbbbbbbbbbb)$" {
		t.Fatalf("site list: %s %s", op, v)
	}
	re := regexp.MustCompile(v)
	for nas, want := range map[string]bool{"syn-aaaaaaaaaaa": true, "syn-bbbbbbbbbbb": true, "syn-aaaaaaaaaaaX": false, "xsyn-aaaaaaaaaaa": false, "syn-ccccccccccc": false} {
		if re.MatchString(nas) != want {
			t.Errorf("%s matched=%v", nas, !want)
		}
	}
	if _, v, _ := SiteNASCheck([]string{"a.b", "c|d"}); v != `^(a\.b|c\|d)$` {
		t.Fatalf("metacharacters must be quoted: %s", v)
	}
}

// Voucher grants authenticate on every router of their site (roaming
// between a site's access points); other sites and other orgs never.
func TestVoucherNASCheckCoversTheSite(t *testing.T) {
	pool := isolationDB(t)
	ctx := context.Background()
	org, site, other := uuid.New(), uuid.New(), uuid.New()
	r1, r2, r3 := uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Site NAS')`, org)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Main'),($3,$2,'Other')`, site, org, other)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'R1',$4,$5),($6,$2,$7,'R3',$8,$9)`,
		r1, org, site, r1.String(), testNAS(r1), r3, other, r3.String(), testNAS(r3))
	voucher, payment := uuid.New(), uuid.New()
	ob1, ob2 := uuid.New(), uuid.New()
	exec(`INSERT INTO entitlements(id,org_id,router_id,site_id,source,package_snapshot,starts_at,expires_at,status) VALUES
		($1,$3,$4,$5,'voucher','{"duration_sec":3600,"rate_limit":"1M/1M","shared_users":1}',now(),now()+interval '1 hour','pending_fulfillment'),
		($2,$3,$4,$5,'payment','{"duration_sec":3600,"rate_limit":"1M/1M","shared_users":1}',now(),now()+interval '1 hour','pending_fulfillment')`,
		voucher, payment, org, r1, site)
	exec(`INSERT INTO outbox(id,org_id,aggregate_type,aggregate_id,event_type,payload) VALUES($1,$3,'entitlement',$4,'provision','{}'),($2,$3,'entitlement',$5,'provision','{}')`, ob1, ob2, org, voucher, payment)
	p := NewProvisioner(pool)
	if err := p.ProcessProvision(ctx, ob1, org, voucher); err != nil {
		t.Fatal(err)
	}
	if err := p.ProcessProvision(ctx, ob2, org, payment); err != nil {
		t.Fatal(err)
	}
	nasRow := func(ent uuid.UUID) (string, string) {
		t.Helper()
		var op, v string
		if err := pool.QueryRow(ctx, `SELECT op, value FROM radcheck WHERE username=$1 AND attribute='NAS-Identifier'`, LoginUsername("hotspot", "", "", ent)).Scan(&op, &v); err != nil {
			t.Fatal(err)
		}
		return op, v
	}
	if op, v := nasRow(voucher); op != "==" || v != testNAS(r1) {
		t.Fatalf("single-router site: %s %s", op, v)
	}

	// A second router joins the site: the refresh widens live voucher grants only.
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'R2',$4,$5)`, r2, org, site, r2.String(), testNAS(r2))
	n, err := RefreshSiteNAS(ctx, pool, org, site)
	if err != nil || n != 1 {
		t.Fatalf("refresh rewrote %d grants: %v", n, err)
	}
	op, v := nasRow(voucher)
	if op != "=~" {
		t.Fatalf("voucher op %s", op)
	}
	re := regexp.MustCompile(v)
	if !re.MatchString(testNAS(r1)) || !re.MatchString(testNAS(r2)) || re.MatchString(testNAS(r3)) {
		t.Fatalf("voucher NAS check %s", v)
	}
	if op, v := nasRow(payment); op != "==" || v != testNAS(r1) {
		t.Fatalf("payment grants stay router-pinned: %s %s", op, v)
	}
	var rows int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM radcheck WHERE username=$1 AND attribute='NAS-Identifier'`, LoginUsername("hotspot", "", "", voucher)).Scan(&rows)
	if rows != 1 {
		t.Fatalf("exactly one NAS check row, got %d", rows)
	}
	// A provision after the join writes the site list directly.
	exec(`UPDATE entitlements SET status='pending_fulfillment' WHERE id=$1`, voucher)
	ob3 := uuid.New()
	exec(`INSERT INTO outbox(id,org_id,aggregate_type,aggregate_id,event_type,payload) VALUES($1,$2,'entitlement',$3,'provision','{}')`, ob3, org, voucher)
	if err := p.ProcessProvision(ctx, ob3, org, voucher); err != nil {
		t.Fatal(err)
	}
	if op, _ := nasRow(voucher); op != "=~" {
		t.Fatal("provision must write the site list")
	}
}
