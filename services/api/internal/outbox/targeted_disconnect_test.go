package outbox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/fleet"
)

func TestAdminSessionKickPreservesGrantAndOtherSessions(t *testing.T) {
	f := newTakeoverFixture(t)
	ctx := context.Background()
	targetSession, otherSession := "admin-target-"+uuid.NewString(), "admin-other-"+uuid.NewString()
	targetUnique, otherUnique := uuid.NewString(), uuid.NewString()
	for _, session := range []struct{ id, unique string }{
		{targetSession, targetUnique},
		{otherSession, otherUnique},
	} {
		if _, err := f.pool.Exec(ctx, `
			INSERT INTO radacct(acctsessionid,acctuniqueid,username,nasipaddress,callingstationid,acctstarttime,acctupdatetime)
			VALUES($1,$2,$3,'10.99.0.7',$4,NOW(),NOW())`,
			session.id, session.unique, f.username, oldMAC); err != nil {
			t.Fatal(err)
		}
	}

	var request fleet.CoARequest
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/coa" {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		_ = json.NewEncoder(w).Encode(fleet.CoAResponse{Accepted: true, Code: "Disconnect-ACK"})
	}))
	defer hub.Close()

	runner := NewRunner(f.pool, nil, fleet.NewHubClient(hub.URL, "fixture"), nil, nil).WithRadiusSecret("fixture")
	payload, _ := json.Marshal(map[string]any{
		"entitlement_id": f.ent.String(), "reason": "admin_coa_kick",
		"acct_unique_id": targetUnique, "preserve_entitlement": true,
	})
	if err := runner.handleCoA(ctx, uuid.New(), f.org, payload, "disconnect"); err != nil {
		t.Fatal(err)
	}
	if request.AcctSessionID != targetSession || request.TargetIP != "10.99.0.7" {
		t.Fatalf("wrong CoA target: %+v", request)
	}
	if !f.stopped(t, targetSession) || f.stopped(t, otherSession) {
		t.Fatal("admin kick did not isolate the requested accounting session")
	}
	f.credentialsKept(t)
}
