package migrations

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// 000085-000088: voucher grant lookup, per-grant device slots, the org
// device policy and the site NAS refresh outbox event. Additive, and each
// down file removes exactly what its up added.
func TestVoucherSessionMigrations(t *testing.T) {
	p := migratedTestDB(t)
	ctx := context.Background()
	exec := func(q string, args ...any) error {
		_, err := p.Exec(ctx, q, args...)
		return err
	}
	must := func(q string, args ...any) {
		t.Helper()
		if err := exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exists := func(q string, args ...any) bool {
		t.Helper()
		var ok bool
		if err := p.QueryRow(ctx, q, args...).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	checkUp := func() {
		t.Helper()
		if !exists(`SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = 'idx_entitlements_voucher_grants')`) {
			t.Fatal("000085: voucher grant index missing")
		}
		if !exists(`SELECT relrowsecurity FROM pg_class WHERE relname = 'entitlement_devices'`) {
			t.Fatal("000086: entitlement_devices must have RLS")
		}
	}
	checkUp()

	org, site, router := uuid.New(), uuid.New(), uuid.New()
	must(`INSERT INTO organizations(id,name) VALUES($1,'Voucher sessions')`, org)
	var policy string
	var perHour int
	if err := p.QueryRow(ctx, `SELECT voucher_device_policy, voucher_takeovers_per_hour FROM organizations WHERE id=$1`, org).Scan(&policy, &perHour); err != nil {
		t.Fatal(err)
	}
	if policy != "takeover" || perHour != 3 {
		t.Fatalf("000087 defaults: policy=%q per_hour=%d", policy, perHour)
	}
	if exec(`UPDATE organizations SET voucher_device_policy='anything' WHERE id=$1`, org) == nil {
		t.Fatal("000087: unknown device policy accepted")
	}
	must(`UPDATE organizations SET voucher_device_policy='strict' WHERE id=$1`, org)
	if exec(`UPDATE organizations SET voucher_takeovers_per_hour=-1 WHERE id=$1`, org) == nil {
		t.Fatal("000087: negative takeover budget accepted")
	}

	must(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site')`, site, org)
	must(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'R',$4,$5)`,
		router, org, site, router.String(), "syn-"+strings.ReplaceAll(router.String()[:12], "-", ""))
	ent := uuid.New()
	must(`INSERT INTO entitlements(id,org_id,router_id,site_id,service_type,source,package_snapshot,starts_at,expires_at,status,radius_username)
		VALUES($1,$2,$3,$4,'hotspot','voucher','{}',now(),now()+interval '1 hour','active',$5)`, ent, org, router, site, "v-"+ent.String()[:8])

	var first uuid.UUID
	if err := p.QueryRow(ctx, `INSERT INTO entitlement_devices(entitlement_id,mac,router_id) VALUES($1,'aa:aa:aa:aa:aa:01',$2) RETURNING id`, ent, router).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if exec(`INSERT INTO entitlement_devices(entitlement_id,mac,router_id) VALUES($1,'aa:aa:aa:aa:aa:02',$2)`, ent, router) == nil {
		t.Fatal("000086: a grant must have one current device")
	}
	if exec(`UPDATE entitlement_devices SET released_at=now(), released_reason='stolen' WHERE id=$1`, first) == nil {
		t.Fatal("000086: unknown released_reason accepted")
	}
	var second uuid.UUID
	must(`UPDATE entitlement_devices SET released_at=now(), released_reason='takeover' WHERE id=$1`, first)
	if err := p.QueryRow(ctx, `INSERT INTO entitlement_devices(entitlement_id,mac,router_id) VALUES($1,'aa:aa:aa:aa:aa:02',$2) RETURNING id`, ent, router).Scan(&second); err != nil {
		t.Fatalf("000086: takeover must free the slot: %v", err)
	}
	must(`UPDATE entitlement_devices SET replaced_by=$2 WHERE id=$1`, first, second)
	must(`DELETE FROM entitlements WHERE id=$1`, ent)
	if exists(`SELECT EXISTS (SELECT 1 FROM entitlement_devices WHERE entitlement_id=$1)`, ent) {
		t.Fatal("000086: device rows must go with their grant")
	}

	must(`INSERT INTO outbox(org_id,aggregate_type,aggregate_id,event_type,payload) VALUES($1,'site',$2,'radius_site_nas_refresh','{}')`, org, site)
	must(`DELETE FROM outbox WHERE event_type='radius_site_nas_refresh'`)

	for _, f := range []string{
		"000088_outbox_radius_site_nas.down.sql", "000087_org_voucher_device_policy.down.sql",
		"000086_entitlement_devices.down.sql", "000085_voucher_grants_index.down.sql",
	} {
		script, err := FS.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		must(string(script))
	}
	if exists(`SELECT to_regclass('public.entitlement_devices') IS NOT NULL`) ||
		exists(`SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = 'idx_entitlements_voucher_grants')`) ||
		exists(`SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='organizations' AND column_name='voucher_device_policy')`) {
		t.Fatal("down files must remove what the up files added")
	}
	if exec(`INSERT INTO outbox(org_id,aggregate_type,aggregate_id,event_type,payload) VALUES($1,'site',$2,'radius_site_nas_refresh','{}')`, org, site) == nil {
		t.Fatal("000088 down must restore the event_type check")
	}
	for _, f := range []string{
		"000085_voucher_grants_index.up.sql", "000086_entitlement_devices.up.sql",
		"000087_org_voucher_device_policy.up.sql", "000088_outbox_radius_site_nas.up.sql",
	} {
		script, err := FS.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		must(string(script))
	}
	checkUp()
}
