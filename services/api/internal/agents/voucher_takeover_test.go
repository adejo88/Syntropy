package agents

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

type fakeKicker struct {
	payloads []map[string]string
	err      error
}

func (f *fakeKicker) KickTakeover(_ context.Context, _ uuid.UUID, payload json.RawMessage) error {
	var m map[string]string
	_ = json.Unmarshal(payload, &m)
	f.payloads = append(f.payloads, m)
	return f.err
}

const (
	tkOld = "AA:AA:AA:AA:AD:01"
	tkNew = "AA:AA:AA:AA:AD:02"
	tkMAC = "AA:AA:AA:AA:AD:03"
)

// takeoverSetup redeems the code on tkOld, makes the grant live and gives
// tkOld an open session.
func takeoverSetup(t *testing.T, maxRedemptions int, kick *fakeKicker, enabled bool) (multiGrantFixture, RedeemResult) {
	t.Helper()
	pool := isolationDB(t)
	f := newMultiGrantFixture(t, pool, maxRedemptions)
	f.svc = f.svc.WithTakeover(enabled, kick)
	first, err := f.svc.RedeemVoucher(context.Background(), f.code, f.slug, tkOld)
	if err != nil {
		t.Fatal(err)
	}
	f.activate(t, first.EntitlementID, tkOld)
	f.openSession(t, first.EntitlementID, tkOld, "20 seconds")
	return f, first
}

func (f multiGrantFixture) openSession(t *testing.T, entID uuid.UUID, mac, age string) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `
		INSERT INTO radacct(acctsessionid,acctuniqueid,username,nasipaddress,callingstationid,acctstarttime,acctupdatetime)
		SELECT 'sess-'||left(md5(random()::text),8), gen_random_uuid()::text, radius_username, '10.99.0.8', $2,
		       now()-$3::interval, now()-$3::interval
		FROM entitlements WHERE id=$1`, entID, mac, age); err != nil {
		t.Fatal(err)
	}
}

func TestVoucherTakeoverMovesGrantAndKicksOldPhone(t *testing.T) {
	ctx := context.Background()
	kick := &fakeKicker{}
	f, first := takeoverSetup(t, 1, kick, true)

	got, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, tkNew)
	if err != nil {
		t.Fatalf("takeover: %v", err)
	}
	if got.EntitlementID != first.EntitlementID || !got.Ready || got.Password == "" || got.Username == "" {
		t.Fatalf("takeover must hand the same grant's credentials to the new phone: %+v", got)
	}
	if len(kick.payloads) != 1 {
		t.Fatalf("old phone must be kicked synchronously, got %d kicks", len(kick.payloads))
	}
	p := kick.payloads[0]
	if p["reason"] != "takeover" || p["new_mac"] == "" || p["old_mac"] == "" || p["old_acct_session_id"] == "" || p["username"] != got.Username {
		t.Fatalf("kick payload %+v", p)
	}
	var curMAC, bindMAC string
	var released int
	if err := f.pool.QueryRow(ctx, `SELECT mac::text FROM entitlement_devices WHERE entitlement_id=$1 AND released_at IS NULL`, first.EntitlementID).Scan(&curMAC); err != nil {
		t.Fatal(err)
	}
	_ = f.pool.QueryRow(ctx, `SELECT count(*) FROM entitlement_devices WHERE entitlement_id=$1 AND released_reason='takeover' AND replaced_by IS NOT NULL`, first.EntitlementID).Scan(&released)
	_ = f.pool.QueryRow(ctx, `SELECT mac_address::text FROM session_bindings WHERE entitlement_id=$1`, first.EntitlementID).Scan(&bindMAC)
	if curMAC != "aa:aa:aa:aa:ad:02" || bindMAC != "aa:aa:aa:aa:ad:02" || released != 1 {
		t.Fatalf("device rows: current=%s binding=%s released=%d", curMAC, bindMAC, released)
	}
	var obStatus string
	if err := f.pool.QueryRow(ctx, `SELECT status FROM outbox WHERE aggregate_id=$1 AND event_type='coa_disconnect' AND payload->>'reason'='takeover'`, first.EntitlementID).Scan(&obStatus); err != nil || obStatus != "done" {
		t.Fatalf("a kicked takeover leaves its outbox row done: %q %v", obStatus, err)
	}
	var radcheck int
	_ = f.pool.QueryRow(ctx, `SELECT count(*) FROM radcheck WHERE username=$1`, got.Username).Scan(&radcheck)
	if radcheck != 1 {
		t.Fatal("takeover keeps credentials")
	}
	// The new phone resumes normally; a third phone inside the cooldown is refused.
	if again, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, tkNew); err != nil || again.EntitlementID != first.EntitlementID {
		t.Fatalf("new phone resume: %v", err)
	}
	if _, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, tkMAC); !errors.Is(err, ErrTakeoverLimit) {
		t.Fatalf("second takeover inside 60s: %v, want ErrTakeoverLimit", err)
	}
	var audits int
	_ = f.pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='voucher.redeem' AND metadata->>'takeover'='true' AND entity_id=(SELECT source_id FROM entitlements WHERE id=$1)`, first.EntitlementID).Scan(&audits)
	if audits != 1 {
		t.Fatalf("each takeover is audited once, got %d", audits)
	}
}

func TestVoucherTakeoverRetriesWhenKickFails(t *testing.T) {
	kick := &fakeKicker{err: errors.New("nas unreachable")}
	f, first := takeoverSetup(t, 1, kick, true)
	got, err := f.svc.RedeemVoucher(context.Background(), f.code, f.slug, tkNew)
	if err != nil || !got.Ready {
		t.Fatalf("a failed kick still returns credentials: %v", err)
	}
	var status string
	_ = f.pool.QueryRow(context.Background(), `SELECT status FROM outbox WHERE aggregate_id=$1 AND payload->>'reason'='takeover'`, first.EntitlementID).Scan(&status)
	if status != "pending" {
		t.Fatalf("worker must retry the kick, outbox status %q", status)
	}
}

func TestVoucherTakeoverRefusals(t *testing.T) {
	ctx := context.Background()
	t.Run("feature flag off", func(t *testing.T) {
		kick := &fakeKicker{}
		f, _ := takeoverSetup(t, 1, kick, false)
		if _, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, tkNew); !errors.Is(err, ErrDeviceLocked) || len(kick.payloads) != 0 {
			t.Fatalf("flag off: %v kicks=%d", err, len(kick.payloads))
		}
	})
	t.Run("strict org", func(t *testing.T) {
		kick := &fakeKicker{}
		f, first := takeoverSetup(t, 1, kick, true)
		if _, err := f.pool.Exec(ctx, `UPDATE organizations SET voucher_device_policy='strict' WHERE id=(SELECT org_id FROM entitlements WHERE id=$1)`, first.EntitlementID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, tkNew); !errors.Is(err, ErrDeviceLocked) || len(kick.payloads) != 0 {
			t.Fatalf("strict: %v", err)
		}
	})
	t.Run("hourly budget", func(t *testing.T) {
		kick := &fakeKicker{}
		f, first := takeoverSetup(t, 1, kick, true)
		if _, err := f.pool.Exec(ctx, `UPDATE organizations SET voucher_takeovers_per_hour=1 WHERE id=(SELECT org_id FROM entitlements WHERE id=$1)`, first.EntitlementID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(ctx, `INSERT INTO entitlement_devices(entitlement_id,mac,bound_at,released_at,released_reason) VALUES($1,'aa:aa:aa:aa:ad:09',now()-interval '20 minutes',now()-interval '10 minutes','takeover')`, first.EntitlementID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, tkNew); !errors.Is(err, ErrTakeoverLimit) {
			t.Fatalf("budget: %v", err)
		}
	})
}

func TestVoucherTakeoverOnSharedCode(t *testing.T) {
	ctx := context.Background()
	kick := &fakeKicker{}
	f, first := takeoverSetup(t, 2, kick, true)
	second, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, tkNew)
	if err != nil {
		t.Fatal(err)
	}
	f.activate(t, second.EntitlementID, tkNew)
	f.openSession(t, second.EntitlementID, tkNew, "10 seconds")
	if _, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, tkMAC); !errors.Is(err, ErrAllDevicesBusy) || len(kick.payloads) != 0 {
		t.Fatalf("both phones online: %v kicks=%d", err, len(kick.payloads))
	}
	// The first phone went quiet: its slot is taken without kicking anyone online.
	if _, err := f.pool.Exec(ctx, `UPDATE radacct SET acctupdatetime=now()-interval '10 minutes' WHERE username=(SELECT radius_username FROM entitlements WHERE id=$1)`, first.EntitlementID); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, tkMAC)
	if err != nil || got.EntitlementID != first.EntitlementID {
		t.Fatalf("idle slot takeover: %v got %s want %s", err, got.EntitlementID, first.EntitlementID)
	}
}

func TestTakeoverErrorsAreNotBruteForce(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{ErrTakeoverLimit, http.StatusTooManyRequests, "VOUCHER_TAKEOVER_LIMIT"},
		{ErrAllDevicesBusy, http.StatusConflict, "VOUCHER_ALL_DEVICES_ONLINE"},
	} {
		got := redeemErrorFor(c.err)
		if got.status != c.status || got.code != c.code || got.countsAsFailure || got.message == "" {
			t.Errorf("%v: %+v", c.err, got)
		}
	}
}
