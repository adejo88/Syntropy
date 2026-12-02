package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/fleet"
)

// Fakes only: no CoA or router API traffic leaves the test.
type fakeCoA struct {
	reqs []fleet.CoARequest
	resp fleet.CoAResponse
	err  error
}

func (f *fakeCoA) SendCoA(_ context.Context, req fleet.CoARequest) (fleet.CoAResponse, error) {
	f.reqs = append(f.reqs, req)
	return f.resp, f.err
}

type fakeROS struct {
	users []string
	out   fleet.PushOutcome
}

func (f *fakeROS) HotspotDisconnectFallback(_ context.Context, _, _ uuid.UUID, username string) (fleet.PushOutcome, error) {
	f.users = append(f.users, username)
	return f.out, nil
}

type takeoverFixture struct {
	pool     *pgxpool.Pool
	org      uuid.UUID
	router   uuid.UUID
	ent      uuid.UUID
	username string
	nas      string
}

const (
	oldMAC = "AA:AA:AA:AA:AC:01"
	newMAC = "AA:AA:AA:AA:AC:02"
)

func newTakeoverFixture(t *testing.T) takeoverFixture {
	t.Helper()
	pool := coaTestPool(t)
	ctx := context.Background()
	f := takeoverFixture{pool: pool, org: uuid.New(), router: uuid.New(), ent: uuid.New()}
	site := uuid.New()
	f.username = "tk-" + f.ent.String()[:8]
	f.nas = "syn-" + strings.ReplaceAll(f.router.String()[:12], "-", "")
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organizations(id,name) VALUES($1,'Takeover')`, []any{f.org}},
		{`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Site')`, []any{site, f.org}},
		// 10.99.x is a fixture tunnel address; the fakes never dial it.
		{`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier,wg_allowed_ip) VALUES($1,$2,$3,'R',$4,$5,'10.99.0.7/32')`, []any{f.router, f.org, site, f.router.String(), f.nas}},
		{`INSERT INTO entitlements(id,org_id,router_id,site_id,service_type,source,package_snapshot,starts_at,expires_at,status,radius_username)
			VALUES($1,$2,$3,$4,'hotspot','voucher','{}',now(),now()+interval '1 hour','active',$5)`, []any{f.ent, f.org, f.router, site, f.username}},
		{`INSERT INTO radcheck(username,attribute,op,value) VALUES($1,'Cleartext-Password',':=','keep-me')`, []any{f.username}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	return f
}

func (f takeoverFixture) openSession(t *testing.T, sessionID, mac, age string) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `
		INSERT INTO radacct(acctsessionid,acctuniqueid,username,nasipaddress,callingstationid,acctstarttime,acctupdatetime)
		VALUES($1,$2,$3,'10.99.0.7',$4,now()-$5::interval,now()-$5::interval)`,
		sessionID, uuid.NewString(), f.username, mac, age); err != nil {
		t.Fatal(err)
	}
}

func (f takeoverFixture) stopped(t *testing.T, sessionID string) bool {
	t.Helper()
	var stopped bool
	if err := f.pool.QueryRow(context.Background(), `SELECT acctstoptime IS NOT NULL FROM radacct WHERE acctsessionid=$1 AND username=$2`, sessionID, f.username).Scan(&stopped); err != nil {
		t.Fatal(err)
	}
	return stopped
}

func (f takeoverFixture) payload(sessionID string) json.RawMessage {
	b, _ := json.Marshal(TakeoverPayload{
		EntitlementID: f.ent.String(), Reason: CoAReasonTakeover, Username: f.username,
		OldAcctSessionID: sessionID, OldMAC: oldMAC, NewMAC: newMAC,
	})
	return b
}

func (f takeoverFixture) credentialsKept(t *testing.T) {
	t.Helper()
	var n int
	var status string
	_ = f.pool.QueryRow(context.Background(), `SELECT count(*) FROM radcheck WHERE username=$1`, f.username).Scan(&n)
	_ = f.pool.QueryRow(context.Background(), `SELECT status FROM entitlements WHERE id=$1`, f.ent).Scan(&status)
	if n != 1 || status != "active" {
		t.Fatalf("takeover must keep credentials and the grant: radcheck=%d status=%s", n, status)
	}
}

func TestTakeoverKicksOldSessionByCoA(t *testing.T) {
	f := newTakeoverFixture(t)
	f.openSession(t, "old-1", oldMAC, "30 seconds")
	coa := &fakeCoA{resp: fleet.CoAResponse{Accepted: true, Code: "Disconnect-ACK"}}
	ros := &fakeROS{}
	k := &TakeoverKicker{pool: f.pool, coa: coa, ros: ros, secret: func(context.Context, string) string { return "fixture" }}
	if err := k.Kick(context.Background(), f.org, f.payload("old-1")); err != nil {
		t.Fatal(err)
	}
	if len(coa.reqs) != 1 || coa.reqs[0].AcctSessionID != "old-1" || coa.reqs[0].TargetIP != "10.99.0.7" ||
		coa.reqs[0].Action != "disconnect" || coa.reqs[0].NasIdentifier != f.nas {
		t.Fatalf("CoA must target the old session on the NAS that holds it: %+v", coa.reqs)
	}
	if len(ros.users) != 0 {
		t.Fatal("no router API fallback after an ACK")
	}
	if !f.stopped(t, "old-1") {
		t.Fatal("old radacct row must be closed")
	}
	f.credentialsKept(t)
}

func TestTakeoverFallsBackToRouterAPIOnlyBeforeNewPhoneLogsIn(t *testing.T) {
	f := newTakeoverFixture(t)
	f.openSession(t, "old-2", oldMAC, "30 seconds")
	coa := &fakeCoA{err: errors.New("COA_TIMEOUT")}
	ros := &fakeROS{out: fleet.PushOutcome{Applied: true}}
	k := &TakeoverKicker{pool: f.pool, coa: coa, ros: ros, secret: func(context.Context, string) string { return "" }}
	if err := k.Kick(context.Background(), f.org, f.payload("old-2")); err != nil {
		t.Fatal(err)
	}
	if len(ros.users) != 1 || ros.users[0] != f.username || !f.stopped(t, "old-2") {
		t.Fatalf("router API fallback: users=%v", ros.users)
	}

	// The new phone is online now: removing by username would kick it too.
	f.openSession(t, "old-3", oldMAC, "30 seconds")
	f.openSession(t, "new-1", newMAC, "5 seconds")
	ros.users = nil
	if err := k.Kick(context.Background(), f.org, f.payload("old-3")); err == nil {
		t.Fatal("an unkicked old session must be retried")
	}
	if len(ros.users) != 0 {
		t.Fatal("router API fallback must not run while the new phone is online")
	}
	if f.stopped(t, "new-1") {
		t.Fatal("the new phone's session must never be touched")
	}
	f.credentialsKept(t)
}

func TestTakeoverClosesStaleOrMissingSessions(t *testing.T) {
	f := newTakeoverFixture(t)
	coa := &fakeCoA{err: errors.New("COA_TIMEOUT")}
	ros := &fakeROS{}
	k := &TakeoverKicker{pool: f.pool, coa: coa, ros: ros, secret: func(context.Context, string) string { return "" }}
	if err := k.Kick(context.Background(), f.org, f.payload("gone")); err != nil {
		t.Fatalf("nothing open is a finished kick: %v", err)
	}
	if len(coa.reqs) != 0 {
		t.Fatal("no CoA for a session that is not open")
	}
	f.openSession(t, "ghost", oldMAC, "10 minutes")
	if err := k.Kick(context.Background(), f.org, f.payload("ghost")); err != nil {
		t.Fatalf("a ghost row is closed even when the router cannot be reached: %v", err)
	}
	if !f.stopped(t, "ghost") {
		t.Fatal("stale radacct row must be closed")
	}
	f.credentialsKept(t)
}

func TestIsTakeoverPayload(t *testing.T) {
	if !isTakeoverPayload(json.RawMessage(`{"reason":"takeover"}`)) || isTakeoverPayload(json.RawMessage(`{"reason":"revoked"}`)) || isTakeoverPayload(nil) {
		t.Fatal("only reason=takeover takes the keep-credentials path")
	}
}
