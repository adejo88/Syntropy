package platformadmin

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

func TestPlatformMFARoutesRefuseLocalEnrollment(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	h := NewHandler(app, tokens)
	router := platformRouter(h, tokens)
	home, uid := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organizations(id, name) VALUES ($1,'MFA Home')`, []any{home}},
		{`INSERT INTO users(id, email, is_platform_admin) VALUES ($1,'mfa@example.test',true)`, []any{uid}},
		{`INSERT INTO org_members(org_id, user_id, role, status, joined_at) VALUES ($1,$2,'owner','active',now())`, []any{home, uid}},
	} {
		if _, err := adminPool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(q.sql, err)
		}
	}
	tok, _, err := tokens.IssueAccessFull(uid, home, auth.RoleOwner, "mfa@example.test", "member", true)
	if err != nil {
		t.Fatal(err)
	}
	status := getRec(router, "/v1/platform/mfa", tok)
	if status.Code != 200 || !strings.Contains(status.Body.String(), `"enabled":false`) || !strings.Contains(status.Body.String(), `"pending":false`) {
		t.Fatalf("status %d %s", status.Code, status.Body.String())
	}
	for _, path := range []string{"/v1/platform/mfa/enroll", "/v1/platform/mfa/confirm", "/v1/platform/mfa/disable"} {
		rec := postRec(router, path, tok, `{"code":"123456"}`)
		if rec.Code != 410 || !strings.Contains(rec.Body.String(), "MFA_AUTHENTICATOR") {
			t.Fatalf("%s %d %s", path, rec.Code, rec.Body.String())
		}
	}
}
