package migrations

import (
	"context"
	"testing"
)

const migration65 = "000069_live_router_tunnel_nas.up.sql"

func TestLiveRouterTunnelNASIsAddedOnceWithPlatformSecret(t *testing.T) {
	p := migratedTestDB(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := p.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	run65 := func() {
		t.Helper()
		script, err := FS.ReadFile(migration65)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(script))
	}
	count := func() int {
		t.Helper()
		var n int
		if err := p.QueryRow(ctx, `SELECT count(*) FROM nas WHERE router_id = 'bbccb1b3-ad51-463b-a6bc-3fec691eb21b'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Fresh DB (the full up chain already ran 000069): no live router, no row.
	if n := count(); n != 0 {
		t.Fatalf("fresh db: %d rows, want 0", n)
	}

	// Pre-multitenant production shape: live org/router on 10.0.0.2 and the
	// platform catch-all row, but no per-router tunnel row.
	exec(`INSERT INTO organizations (id, name) VALUES ('506a3ec4-2337-492c-9897-8a0d213bace8', 'Live fixture')`)
	exec(`INSERT INTO sites (id, org_id, name) VALUES ('11111111-1111-1111-1111-111111111111', '506a3ec4-2337-492c-9897-8a0d213bace8', 'Main')`)
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, wg_allowed_ip, status)
		VALUES ('bbccb1b3-ad51-463b-a6bc-3fec691eb21b', '506a3ec4-2337-492c-9897-8a0d213bace8',
		        '11111111-1111-1111-1111-111111111111', 'Live', 'live-gate', 'syn-bbccb1b3ad5', '10.0.0.2', 'online')`)

	// Without a catch-all row there is no secret to copy: still a no-op.
	run65()
	if n := count(); n != 0 {
		t.Fatalf("no catch-all: %d rows, want 0", n)
	}

	exec(`INSERT INTO nas (nasname, shortname, type, secret, description)
		VALUES ('0.0.0.0/0', 'syntropy-cgnat', 'other', 'fixture-platform-secret', 'catch-all')`)
	run65()
	run65() // idempotent
	if n := count(); n != 1 {
		t.Fatalf("after 000069: %d rows, want 1", n)
	}
	var secret string
	if err := p.QueryRow(ctx, `SELECT syntropy_radius_client('10.0.0.2'::inet)`).Scan(&secret); err != nil {
		t.Fatal(err)
	}
	if secret != "fixture-platform-secret" {
		t.Fatal("tunnel client for 10.0.0.2 must resolve to the platform secret")
	}

	// An existing row (e.g. written by enroll) is never replaced.
	exec(`UPDATE nas SET secret = 'enrolled-secret', description = 'tier A tunnel client' WHERE router_id = 'bbccb1b3-ad51-463b-a6bc-3fec691eb21b'`)
	run65()
	if err := p.QueryRow(ctx, `SELECT secret FROM nas WHERE router_id = 'bbccb1b3-ad51-463b-a6bc-3fec691eb21b'`).Scan(&secret); err != nil {
		t.Fatal(err)
	}
	if secret != "enrolled-secret" || count() != 1 {
		t.Fatal("existing nas row must be left unchanged")
	}
}
