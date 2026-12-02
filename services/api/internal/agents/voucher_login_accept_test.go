package agents

import (
	"context"
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
)

// radiusAccepts evaluates the radcheck rows the way FreeRADIUS's sql module
// does for an Access-Request carrying a PAP password from a hotspot router:
// Cleartext-Password, NAS-Identifier (== and =~) and Simultaneous-Use against
// open radacct rows. It is the check the router's /login POST ends up in.
func radiusAccepts(t *testing.T, pool *pgxpool.Pool, username, password, nas string) (bool, string) {
	t.Helper()
	ctx := context.Background()
	rows, err := pool.Query(ctx, `SELECT attribute, op, value FROM radcheck WHERE username=$1`, username)
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ attr, op, val string }
	var checks []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.attr, &r.op, &r.val); err != nil {
			t.Fatal(err)
		}
		checks = append(checks, r)
	}
	rows.Close()
	if len(checks) == 0 {
		return false, "user not found"
	}
	simul := 0
	for _, c := range checks {
		switch c.attr {
		case "Cleartext-Password":
			if c.val != password {
				return false, "bad password"
			}
		case "NAS-Identifier":
			ok := c.val == nas
			if c.op == "=~" {
				ok = regexp.MustCompile(c.val).MatchString(nas)
			}
			if !ok {
				return false, "wrong NAS"
			}
		case "Simultaneous-Use":
			simul = 1
			if c.val != "1" {
				simul = 99
			}
		}
	}
	if simul > 0 {
		var open int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM radacct WHERE username=$1 AND acctstoptime IS NULL`, username).Scan(&open); err != nil {
			t.Fatal(err)
		}
		if open >= simul {
			return false, "simultaneous use"
		}
	}
	return true, ""
}

func routerNAS(t *testing.T, pool *pgxpool.Pool, slug string) string {
	t.Helper()
	var nas string
	if err := pool.QueryRow(context.Background(), `SELECT nas_identifier FROM routers WHERE portal_slug=$1`, slug).Scan(&nas); err != nil {
		t.Fatal(err)
	}
	return nas
}

// The credentials the API returns on resume and takeover are what the portal
// posts to the router's /login; this walks them through the RADIUS rules the
// router's Access-Request hits, across the site's routers.
func TestHandedOffCredentialsAreAcceptedAcrossTheSiteOnly(t *testing.T) {
	ctx := context.Background()
	kick := &fakeKicker{}
	f, first := takeoverSetup(t, 1, kick, true)
	nasA, nasB, nasFar := routerNAS(t, f.pool, f.slug), routerNAS(t, f.pool, f.otherSlug), routerNAS(t, f.pool, f.farSlug)

	var user string
	var org, site uuid.UUID
	if err := f.pool.QueryRow(ctx, `SELECT radius_username, org_id, site_id FROM entitlements WHERE id=$1`, first.EntitlementID).Scan(&user, &org, &site); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO radcheck(username,attribute,op,value) VALUES($1,'NAS-Identifier','==','` + nasA + `')`,
		`INSERT INTO radcheck(username,attribute,op,value) VALUES($1,'Simultaneous-Use',':=','1')`,
	} {
		if _, err := f.pool.Exec(ctx, q, user); err != nil {
			t.Fatal(err)
		}
	}
	// What the site refresh (radius_site_nas_refresh) does after provisioning.
	if n, err := radiuswriter.RefreshSiteNAS(ctx, f.pool, org, site); err != nil || n != 1 {
		t.Fatalf("site refresh: %d %v", n, err)
	}

	// Same phone resumes at a sibling router: its stored secret is the one RADIUS holds.
	got, err := f.svc.RedeemVoucher(ctx, f.code, f.otherSlug, tkOld)
	if err != nil || got.Username != user {
		t.Fatalf("resume: %+v %v", got, err)
	}
	// tkOld still has its session open, so a second login is refused...
	if ok, why := radiusAccepts(t, f.pool, got.Username, got.Password, nasB); ok || why != "simultaneous use" {
		t.Fatalf("with the old session open: ok=%v why=%q", ok, why)
	}

	// Takeover by a new phone at the sibling router: kick (closes the old
	// radacct row, as outbox.TakeoverKicker does) then the same credentials log in.
	took, err := f.svc.RedeemVoucher(ctx, f.code, f.otherSlug, tkNew)
	if err != nil || took.Username != user || took.Password == "" {
		t.Fatalf("takeover: %+v %v", took, err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE radacct SET acctstoptime=now() WHERE username=$1 AND acctstoptime IS NULL`, user); err != nil {
		t.Fatal(err)
	}
	for name, nas := range map[string]string{"sold router": nasA, "sibling router": nasB} {
		if ok, why := radiusAccepts(t, f.pool, took.Username, took.Password, nas); !ok {
			t.Errorf("%s: takeover credentials rejected: %s", name, why)
		}
	}
	if ok, why := radiusAccepts(t, f.pool, took.Username, took.Password, nasFar); ok || why != "wrong NAS" {
		t.Errorf("another site must be refused: ok=%v why=%q", ok, why)
	}
	if ok, _ := radiusAccepts(t, f.pool, took.Username, "wrong", nasA); ok {
		t.Error("a wrong password must be refused")
	}
}
