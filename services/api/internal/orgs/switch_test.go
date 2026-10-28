package orgs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

func TestSwitchOrgInactiveKeepsClientResponse(t *testing.T) {
	pool := activeDB(t)
	ctx := context.Background()
	const password = "correct-horse-battery"
	now := time.Now().UTC()
	home, other := uuid.New(), uuid.New()
	if home.String() == liveOrgID || other.String() == liveOrgID {
		t.Fatal("fixture collided with the live organization")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO organizations(id,name) VALUES($1,'Switch home'),($2,'Switch other')`, home, other); err != nil {
		t.Fatal(err)
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	user := uuid.New()
	email := user.String() + "@switch.test"
	if _, err = pool.Exec(ctx, `INSERT INTO users(id,email,password_hash) VALUES($1,$2,$3)`, user, email, hash); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `
		INSERT INTO org_members(org_id,user_id,role,status,joined_at) VALUES
		($1,$2,'owner','active',$3),
		($4,$2,'cashier','active',$5)
	`, home, user, now, other, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	svc := auth.NewService(pool, auth.NewTokenService([]byte("test-access-secret-32b-minimum"), []byte("test-refresh-secret-32b-minimum"), time.Hour, 24*time.Hour))
	h := NewHandler(nil).WithAuth(svc)
	call := func(target uuid.UUID) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/switch-org", strings.NewReader(`{"org_id":"`+target.String()+`"}`))
		req = req.WithContext(middleware.WithPrincipal(req.Context(), &auth.Claims{
			UserID: user, OrgID: home, Email: email, Role: auth.RoleOwner, Typ: "member",
		}))
		rec := httptest.NewRecorder()
		h.SwitchOrg(rec, req)
		return rec
	}
	okRec := call(other)
	if okRec.Code != http.StatusOK {
		t.Fatalf("active switch %d %s", okRec.Code, okRec.Body.String())
	}
	if strings.Contains(okRec.Body.String(), password) {
		t.Fatal("switch response contained the password")
	}
	var audited uuid.UUID
	if err = pool.QueryRow(ctx, `
		SELECT org_id FROM audit_logs
		WHERE action = 'auth.org_switch' AND actor_user_id = $1 AND outcome = 'success'
		ORDER BY created_at DESC LIMIT 1
	`, user).Scan(&audited); err != nil || audited != other {
		t.Fatalf("success audit org=%s err=%v", audited, err)
	}

	for _, status := range []string{"suspended", "deleted"} {
		setOrgStatus(t, pool, other, status)
		rec := call(other)
		var body struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err = json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusForbidden || body.Error.Code != "AUTH_FORBIDDEN" || body.Error.Message != "Not a member of that organization" {
			t.Fatalf("%s client %d %s %s", status, rec.Code, body.Error.Code, body.Error.Message)
		}
		if strings.Contains(rec.Body.String(), "ORG_NOT_ACTIVE") {
			t.Fatal("ORG_NOT_ACTIVE leaked as a client code")
		}
		var reason, target string
		var rowOrg uuid.UUID
		if err = pool.QueryRow(ctx, `
			SELECT org_id, reason, metadata->>'target_org_id'
			FROM audit_logs
			WHERE action = 'auth.org_switch' AND actor_user_id = $1 AND outcome = 'denied'
			ORDER BY created_at DESC LIMIT 1
		`, user).Scan(&rowOrg, &reason, &target); err != nil {
			t.Fatal(err)
		}
		if rowOrg != home || reason != "ORG_NOT_ACTIVE" || target != other.String() {
			t.Fatalf("denial audit org=%s reason=%s target=%s", rowOrg, reason, target)
		}
		if status == "suspended" {
			setOrgStatus(t, pool, other, "active")
		}
	}

	rec := call(uuid.New())
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err = json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "AUTH_FORBIDDEN" || body.Error.Message != "Not a member of that organization" {
		t.Fatalf("non-member %s %s", body.Error.Code, body.Error.Message)
	}
	var reason string
	var rowOrg uuid.UUID
	if err = pool.QueryRow(ctx, `
		SELECT org_id, reason FROM audit_logs
		WHERE action = 'auth.org_switch' AND actor_user_id = $1 AND outcome = 'denied'
		ORDER BY created_at DESC LIMIT 1
	`, user).Scan(&rowOrg, &reason); err != nil || rowOrg != home || reason != "ORG_NOT_MEMBER" {
		t.Fatalf("non-member audit org=%s reason=%s err=%v", rowOrg, reason, err)
	}
}
