package outbox

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// After roaming inside a site, the open session lives on a sibling router;
// revoke/expiry CoA must go to that router, never to another org's.
func TestLiveSessionTargetFollowsRoamingPhone(t *testing.T) {
	f := newTakeoverFixture(t)
	ctx := context.Background()
	var site uuid.UUID
	if err := f.pool.QueryRow(ctx, `SELECT site_id FROM routers WHERE id=$1`, f.router).Scan(&site); err != nil {
		t.Fatal(err)
	}
	sibling := uuid.New()
	// 10.99.x fixture tunnel addresses; nothing is dialed.
	if _, err := f.pool.Exec(ctx, `INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier,wg_allowed_ip) VALUES($1,$2,$3,'Sib',$4,$5,'10.99.0.17/32')`,
		sibling, f.org, site, sibling.String(), "syn-l"+sibling.String()[:10]); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(f.pool, nil, nil, nil, nil)
	if sess, target := r.liveSession(ctx, f.org, f.username); sess != "" || target != "" {
		t.Fatalf("no open session: %q %q", sess, target)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO radacct(acctsessionid,acctuniqueid,username,nasipaddress,callingstationid,acctstarttime,acctupdatetime)
		VALUES('roam-1',gen_random_uuid()::text,$1,'10.99.0.17',$2,now(),now())`, f.username, oldMAC); err != nil {
		t.Fatal(err)
	}
	if sess, target := r.liveSession(ctx, f.org, f.username); sess != "roam-1" || target != "10.99.0.17" {
		t.Fatalf("roamed session: %q %q", sess, target)
	}
	// A NAS address no router of this org owns is never a CoA target.
	if _, err := f.pool.Exec(ctx, `UPDATE radacct SET nasipaddress='10.99.0.250' WHERE acctsessionid='roam-1' AND username=$1`, f.username); err != nil {
		t.Fatal(err)
	}
	if sess, target := r.liveSession(ctx, f.org, f.username); sess != "roam-1" || target != "" {
		t.Fatalf("foreign NAS: %q %q", sess, target)
	}
}
