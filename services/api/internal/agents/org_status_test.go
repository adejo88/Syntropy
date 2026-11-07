package agents

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
)

const liveOrgID = "506a3ec4-2337-492c-9897-8a0d213bace8"

func TestRedeemInactiveOrg(t *testing.T) {
	pool := isolationDB(t)
	ctx := context.Background()
	org := uuid.New()
	if org.String() == liveOrgID {
		t.Fatal("fixture collided with the live organization")
	}
	site, router := uuid.New(), uuid.New()
	slug := router.String()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Redeem status')`, org)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site')`, site, org)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Router',$4,$5)`, router, org, site, slug, "syn-"+strings.ReplaceAll(router.String()[:12], "-", ""))
	hasher, err := voucherhash.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	const code = "ABCDEF2345"
	hash, err := hasher.CodeHash(org, code)
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO vouchers(org_id,code_hash,code_hash_keyed,package_snapshot,price_kobo) VALUES($1,$2,true,'{"duration_sec":3600,"name":"One hour","rate_limit":"1M/1M"}',10000)`, org, hash)
	s := NewService(pool, nil).WithCodeHasher(hasher)

	for _, status := range []string{"suspended", "deleted"} {
		tag, err := pool.Exec(ctx, `
			UPDATE organizations SET status = $2
			WHERE id = $1 AND id <> '506a3ec4-2337-492c-9897-8a0d213bace8'::uuid
		`, org, status)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("status %s: %v rows=%d", status, err, tag.RowsAffected())
		}
		if _, err = s.RedeemVoucher(ctx, code, slug, "AA:BB:CC:DD:EE:FF"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s redeem: %v", status, err)
		}
		var voucherStatus string
		var entitlements int
		if err = pool.QueryRow(ctx, `SELECT status FROM vouchers WHERE org_id=$1 AND code_hash=$2`, org, hash).Scan(&voucherStatus); err != nil || voucherStatus != "unused" {
			t.Fatalf("voucher %q err=%v", voucherStatus, err)
		}
		if err = pool.QueryRow(ctx, `SELECT count(*) FROM entitlements WHERE org_id=$1`, org).Scan(&entitlements); err != nil || entitlements != 0 {
			t.Fatalf("entitlements %d err=%v", entitlements, err)
		}
		var reason string
		if err = pool.QueryRow(ctx, `
			SELECT reason FROM audit_logs
			WHERE action = 'voucher.redeem' AND org_id = $1 AND outcome = 'denied'
			ORDER BY created_at DESC LIMIT 1
		`, org).Scan(&reason); err != nil || reason != "ORG_NOT_ACTIVE" {
			t.Fatalf("audit %q err=%v", reason, err)
		}
	}
}
