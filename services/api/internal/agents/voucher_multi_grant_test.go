package agents

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/radiuswriter"
	"github.com/salanium/syntropy/services/api/internal/voucherhash"
)

// A shared code redeemed by two phones used to resume only the most recent
// grant, because resume joined vouchers.redeemed_entitlement_id. The first
// phone was then refused as a stranger and the refusal counted toward the
// brute-force lockout.
func TestRedeemedVoucherResumesEveryGrant(t *testing.T) {
	pool := isolationDB(t)
	ctx := context.Background()
	f := newMultiGrantFixture(t, pool, 2)
	const macA, macB, macC = "AA:AA:AA:AA:AA:01", "AA:AA:AA:AA:AA:02", "AA:AA:AA:AA:AA:03"

	first, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, macA)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, macB)
	if err != nil {
		t.Fatal(err)
	}
	f.activate(t, first.EntitlementID, macA)
	f.activate(t, second.EntitlementID, macB)

	got, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, macA)
	if err != nil {
		t.Fatalf("first phone must resume its own grant: %v", err)
	}
	if got.EntitlementID != first.EntitlementID || !got.Restored || !got.Ready {
		t.Fatalf("first phone resumed %s restored=%v ready=%v, want %s", got.EntitlementID, got.Restored, got.Ready, first.EntitlementID)
	}
	got, err = f.svc.RedeemVoucher(ctx, f.code, f.slug, macB)
	if err != nil || got.EntitlementID != second.EntitlementID {
		t.Fatalf("second phone resumed %s err=%v, want %s", got.EntitlementID, err, second.EntitlementID)
	}
	if _, err = f.svc.RedeemVoucher(ctx, f.code, f.slug, macC); !errors.Is(err, ErrDeviceLocked) {
		t.Fatalf("third phone on a full code: %v, want ErrDeviceLocked", err)
	}
	// Site-scoped roaming: another router of the same site resumes the same
	// grant; a router of another site is a different location.
	if got, err = f.svc.RedeemVoucher(ctx, f.code, f.otherSlug, macA); err != nil || got.EntitlementID != first.EntitlementID {
		t.Fatalf("same phone at a sibling router resumed %s err=%v, want %s", got.EntitlementID, err, first.EntitlementID)
	}
	if _, err = f.svc.RedeemVoucher(ctx, f.code, f.farSlug, macA); !errors.Is(err, ErrWrongSite) {
		t.Fatalf("same phone at another site: %v, want ErrWrongSite", err)
	}
	if !radiuswriter.VoucherProofOK(ctx, pool, f.hasher, first.EntitlementID, f.code) {
		t.Fatal("the code must prove ownership of every grant it bought, not only the last")
	}
	if !radiuswriter.VoucherProofOK(ctx, pool, f.hasher, second.EntitlementID, f.code) {
		t.Fatal("proof for the latest grant")
	}
	if radiuswriter.VoucherProofOK(ctx, pool, f.hasher, first.EntitlementID, "ZZZZZZ2345") {
		t.Fatal("a wrong code must not prove ownership")
	}
}

func TestRedeemErrorsCountOnlyWrongCodes(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
		counts bool
	}{
		{ErrNotFound, http.StatusNotFound, "VOUCHER_NOT_FOUND", true},
		{ErrForbidden, http.StatusForbidden, "AUTH_FORBIDDEN", true},
		{ErrDeviceLocked, http.StatusForbidden, "VOUCHER_DEVICE_LOCKED", false},
		{ErrWrongSite, http.StatusForbidden, "VOUCHER_WRONG_SITE", false},
		{ErrVoucherUsed, http.StatusConflict, "VOUCHER_USED", false},
		{ErrSessionExpired, http.StatusGone, "SESSION_EXPIRED", false},
		{ErrRedeemByPassed, http.StatusGone, "VOUCHER_REDEEM_BY", false},
		{ErrRateLimited, http.StatusTooManyRequests, "RATE_LIMITED", false},
	}
	for _, c := range cases {
		got := redeemErrorFor(c.err)
		if got.status != c.status || got.code != c.code || got.countsAsFailure != c.counts {
			t.Errorf("%v: got %d %s counts=%v, want %d %s counts=%v", c.err, got.status, got.code, got.countsAsFailure, c.status, c.code, c.counts)
		}
		if strings.TrimSpace(got.message) == "" {
			t.Errorf("%v: empty message", c.err)
		}
	}
}

type multiGrantFixture struct {
	pool      *pgxpool.Pool
	svc       *Service
	hasher    *voucherhash.Hasher
	code      string
	slug      string
	otherSlug string // same site as slug
	farSlug   string // same org, another site
}

func newMultiGrantFixture(t *testing.T, pool *pgxpool.Pool, maxRedemptions int) multiGrantFixture {
	t.Helper()
	ctx := context.Background()
	org, site, far := uuid.New(), uuid.New(), uuid.New()
	routerA, routerB, routerC := uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	nas := func(id uuid.UUID) string { return "syn-" + strings.ReplaceAll(id.String()[:12], "-", "") }
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Multi grant')`, org)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site')`, site, org)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'A',$4,$5),($6,$2,$3,'B',$7,$8)`,
		routerA, org, site, routerA.String(), nas(routerA), routerB, routerB.String(), nas(routerB))
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Far')`, far, org)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'C',$4,$5)`,
		routerC, org, far, routerC.String(), nas(routerC))
	hasher, err := voucherhash.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	code := "MG" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:8])
	code = strings.NewReplacer("0", "2", "1", "3", "I", "J", "L", "K", "O", "P", "U", "V").Replace(code)
	hash, err := hasher.CodeHash(org, code)
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO vouchers(org_id,code_hash,code_hash_keyed,package_snapshot,price_kobo,max_redemptions) VALUES($1,$2,true,'{"duration_sec":3600,"name":"One hour","rate_limit":"1M/1M"}',10000,$3)`, org, hash, maxRedemptions)
	return multiGrantFixture{pool: pool, svc: NewService(pool, nil).WithCodeHasher(hasher), hasher: hasher, code: code, slug: routerA.String(), otherSlug: routerB.String(), farSlug: routerC.String()}
}

// activate stands in for provisioning: the grant is live, bound to mac, and
// has a stored hotspot secret.
func (f multiGrantFixture) activate(t *testing.T, entID uuid.UUID, mac string) {
	t.Helper()
	ctx := context.Background()
	var user string
	if err := f.pool.QueryRow(ctx, `UPDATE entitlements SET status='active' WHERE id=$1 RETURNING radius_username`, entID).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO session_bindings(entitlement_id,mac_address,radius_username) VALUES($1,$2::macaddr,$3)`, entID, mac, user); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO radcheck(username,attribute,op,value) VALUES($1,'Cleartext-Password',':=','secret-'||$2)`, user, entID.String()[:8]); err != nil {
		t.Fatal(err)
	}
}
