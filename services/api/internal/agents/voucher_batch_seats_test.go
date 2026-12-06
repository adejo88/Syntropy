package agents

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
)

// max_redemptions is seats on the printed code. shared_users is concurrent
// sessions on one grant. A family code is N seats with shared_users=1.
func TestIssueOrgBatchStoresMaxRedemptionsWithoutRaisingSharedUsers(t *testing.T) {
	pool := isolationDB(t)
	ctx := context.Background()
	org, pkg, site, router := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	nas := "syn-" + strings.ReplaceAll(router.String()[:12], "-", "")
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Family seats')`, org)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site')`, site, org)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'A',$4,$5)`,
		router, org, site, router.String(), nas)
	exec(`INSERT INTO packages(id,org_id,name,price_kobo,duration_sec,rate_limit,shared_users,active) VALUES($1,$2,'Hour',10000,3600,'1M/1M',1,true)`, pkg, org)

	hasher, err := voucherhash.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(pool, nil).WithCodeHasher(hasher)
	_, codes, err := s.IssueOrgBatch(ctx, org, pkg, 1, 10000, nil, uuid.NewString(), CodeFormat{}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 1 {
		t.Fatalf("issued %d codes, want 1", len(codes))
	}

	var max, used int
	var snap []byte
	if err := pool.QueryRow(ctx, `SELECT COALESCE(max_redemptions,1), COALESCE(redemptions_used,0), package_snapshot FROM vouchers WHERE id=$1`, codes[0].ID).
		Scan(&max, &used, &snap); err != nil {
		t.Fatal(err)
	}
	if max != 3 || used != 0 {
		t.Fatalf("max_redemptions=%d used=%d, want 3 and 0", max, used)
	}
	var m map[string]any
	if err := json.Unmarshal(snap, &m); err != nil {
		t.Fatal(err)
	}
	shared, _ := m["shared_users"].(float64)
	if shared != 1 {
		t.Fatalf("package_snapshot.shared_users=%v, want 1 (cannot share Wi-Fi)", shared)
	}

	code := codes[0].Code
	macs := []string{"AA:AA:AA:AA:AA:01", "AA:AA:AA:AA:AA:02", "AA:AA:AA:AA:AA:03"}
	var ents []uuid.UUID
	for i, mac := range macs {
		got, err := s.RedeemVoucher(ctx, code, router.String(), mac)
		if err != nil {
			t.Fatalf("redeem %d: %v", i+1, err)
		}
		ents = append(ents, got.EntitlementID)
	}
	if _, err := s.RedeemVoucher(ctx, code, router.String(), "AA:AA:AA:AA:AA:04"); err == nil {
		t.Fatal("4th redeem of a 3-seat code must be refused")
	} else if !errors.Is(err, ErrDeviceLocked) && !errors.Is(err, ErrVoucherUsed) {
		t.Fatalf("4th redeem: %v, want ErrDeviceLocked or ErrVoucherUsed", err)
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM entitlements WHERE source='voucher' AND source_id=$1`, codes[0].ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("entitlements=%d, want 3 (one grant per redeem)", n)
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range ents {
		if seen[id] {
			t.Fatalf("duplicate entitlement %s", id)
		}
		seen[id] = true
		var grantSnap []byte
		if err := pool.QueryRow(ctx, `SELECT package_snapshot FROM entitlements WHERE id=$1`, id).Scan(&grantSnap); err != nil {
			t.Fatal(err)
		}
		var gm map[string]any
		if err := json.Unmarshal(grantSnap, &gm); err != nil {
			t.Fatal(err)
		}
		gs, _ := gm["shared_users"].(float64)
		if gs != 1 {
			t.Fatalf("entitlement %s shared_users=%v, want 1", id, gs)
		}
	}
}

func TestIssueOrgBatchDefaultsMaxRedemptionsToOne(t *testing.T) {
	pool := isolationDB(t)
	ctx := context.Background()
	org, pkg := uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Retail default')`, org)
	exec(`INSERT INTO packages(id,org_id,name,price_kobo,duration_sec,rate_limit,shared_users,active) VALUES($1,$2,'Hour',10000,3600,'1M/1M',1,true)`, pkg, org)
	hasher, err := voucherhash.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(pool, nil).WithCodeHasher(hasher)
	_, codes, err := s.IssueOrgBatch(ctx, org, pkg, 1, 10000, nil, uuid.NewString(), CodeFormat{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	var max int
	if err := pool.QueryRow(ctx, `SELECT COALESCE(max_redemptions,1) FROM vouchers WHERE id=$1`, codes[0].ID).Scan(&max); err != nil {
		t.Fatal(err)
	}
	if max != 1 {
		t.Fatalf("max_redemptions=%d, want 1", max)
	}
}

func TestIssueOrgBatchRejectsMaxRedemptionsTooLarge(t *testing.T) {
	s := &Service{}
	_, _, err := s.IssueOrgBatch(context.Background(), uuid.New(), uuid.New(), 1, 10000, nil, uuid.NewString(), CodeFormat{}, 10001)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("got %v, want ErrInvalidInput", err)
	}
}
