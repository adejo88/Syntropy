package migrations

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/acctsync"
	"github.com/salanium/syntropy/services/api/internal/agents"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
)

func TestRedeemByRejectsUnusedPastShelfLife(t *testing.T) {
	pool := migratedTestDB(t)
	ctx := context.Background()
	org, site, router, voucher := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	hasher, err := voucherhash.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	const code = "SHELFCODE99"
	hash, err := hasher.CodeHash(org, code)
	if err != nil {
		t.Fatal(err)
	}
	slug := router.String()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organizations(id,name) VALUES($1,'Redeem By')`, []any{org}},
		{`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site')`, []any{site, org}},
		{`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'R',$4,'syn-ddddddddddd')`, []any{router, org, site, slug}},
		{`INSERT INTO vouchers(id,org_id,code_hash,code_hash_keyed,code_hint,package_snapshot,price_kobo,status,expires_at,redeem_by)
			VALUES($1,$2,$3,true,'SHEL-****','{"name":"Hour","duration_sec":3600}',5000,'unused',NOW()+interval '1 day',NOW()-interval '2 days')`, []any{voucher, org, hash}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	svc := agents.NewService(pool, nil).WithCodeHasher(hasher)
	detail, err := svc.GetVoucher(ctx, org, voucher)
	if err != nil || detail.RedeemBy == nil || detail.ExpiresAt == nil {
		t.Fatalf("voucher detail must expose redeem_by separately from access expiry: %+v %v", detail, err)
	}
	if !detail.RedeemBy.Before(detail.CreatedAt) || detail.Status != "unused" {
		t.Fatalf("past redeem_by=%v status=%s", detail.RedeemBy, detail.Status)
	}
	if _, err := svc.RedeemVoucher(ctx, code, slug, "AA:BB:CC:DD:EE:FF"); !errors.Is(err, agents.ErrRedeemByPassed) {
		t.Fatalf("past redeem_by unused redeem: %v", err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM vouchers WHERE id=$1`, voucher).Scan(&status); err != nil || status != "unused" {
		t.Fatalf("rejected redeem must leave unused status=%q err=%v", status, err)
	}
	var grants int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM entitlements WHERE source_id=$1`, voucher).Scan(&grants); err != nil || grants != 0 {
		t.Fatalf("rejected redeem must not create a grant: grants=%d err=%v", grants, err)
	}
}

func TestRedeemByDoesNotShortenActiveGrant(t *testing.T) {
	pool := migratedTestDB(t)
	ctx := context.Background()
	org, site, router, voucher := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	hasher, err := voucherhash.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	const code = "LIVEGRANT01"
	hash, err := hasher.CodeHash(org, code)
	if err != nil {
		t.Fatal(err)
	}
	slug := router.String()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organizations(id,name) VALUES($1,'Redeem By Live')`, []any{org}},
		{`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site')`, []any{site, org}},
		{`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'R',$4,'syn-eeeeeeeeeee')`, []any{router, org, site, slug}},
		{`INSERT INTO vouchers(id,org_id,code_hash,code_hash_keyed,code_hint,package_snapshot,price_kobo,status,expires_at,redeem_by)
			VALUES($1,$2,$3,true,'LIVE-****','{"name":"Hour","duration_sec":3600}',5000,'unused',NOW()+interval '1 day',NOW()+interval '1 day')`, []any{voucher, org, hash}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	svc := agents.NewService(pool, nil).WithCodeHasher(hasher)
	first, err := svc.RedeemVoucher(ctx, code, slug, "AA:BB:CC:DD:EE:FF")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE entitlements SET status='active' WHERE id=$1`, first.EntitlementID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE vouchers SET redeem_by=NOW()-interval '2 days' WHERE id=$1`, voucher); err != nil {
		t.Fatal(err)
	}
	again, err := svc.RedeemVoucher(ctx, code, slug, "AA:BB:CC:DD:EE:FF")
	if err != nil {
		t.Fatalf("active grant must resume after redeem_by passes: %v", err)
	}
	if again.EntitlementID != first.EntitlementID {
		t.Fatalf("resume entitlement %s want %s", again.EntitlementID, first.EntitlementID)
	}
}

func TestRedeemByAllowsNullShelfLife(t *testing.T) {
	pool := migratedTestDB(t)
	ctx := context.Background()
	org, site, router, voucher := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	hasher, err := voucherhash.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	const code = "NOSHELFLIFE"
	hash, err := hasher.CodeHash(org, code)
	if err != nil {
		t.Fatal(err)
	}
	slug := router.String()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organizations(id,name) VALUES($1,'Redeem By Null')`, []any{org}},
		{`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site')`, []any{site, org}},
		{`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'R',$4,'syn-fffffffffff')`, []any{router, org, site, slug}},
		{`INSERT INTO vouchers(id,org_id,code_hash,code_hash_keyed,code_hint,package_snapshot,price_kobo,status)
			VALUES($1,$2,$3,true,'NULL-****','{"name":"Hour","duration_sec":3600}',5000,'unused')`, []any{voucher, org, hash}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	if _, err := agents.NewService(pool, nil).WithCodeHasher(hasher).RedeemVoucher(ctx, code, slug, "AA:BB:CC:DD:EE:FF"); err != nil {
		t.Fatalf("null redeem_by must still redeem: %v", err)
	}
}

func TestSyncFoldsCountersAbove4GiB(t *testing.T) {
	pool := migratedTestDB(t)
	ctx := context.Background()
	org, ent := uuid.New(), uuid.New()
	username := "e_" + ent.String()
	total := acctsync.CombinedOctets(100, 1) // 4 GiB + 100
	if _, err := pool.Exec(ctx, `INSERT INTO organizations(id,name) VALUES($1,'Gigawords')`, org); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO entitlements(
		id,org_id,source,package_snapshot,starts_at,expires_at,bytes_used,bytes_closed,status,radius_username
	) VALUES($1,$2,'voucher','{}',NOW()-interval '1 hour',NOW()+interval '1 day',0,0,'active',$3)`, ent, org, username); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO session_bindings(entitlement_id,radius_username) VALUES($1,$2)`, ent, username); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO radacct(
		acctsessionid,acctuniqueid,username,acctstarttime,acctupdatetime,acctstoptime,acctinputoctets,acctoutputoctets,acctterminatecause
	) VALUES('gw','gw',$1,NOW()-interval '10 minutes',NOW(),NOW(),$2,0,'NAS-Request')`, username, total); err != nil {
		t.Fatal(err)
	}
	if err := acctsync.Sync(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var closed int64
	if err := pool.QueryRow(ctx, `SELECT bytes_closed FROM entitlements WHERE id=$1`, ent).Scan(&closed); err != nil {
		t.Fatal(err)
	}
	if closed != total {
		t.Fatalf("folded 4GiB+ counters closed=%d want %d", closed, total)
	}
}
