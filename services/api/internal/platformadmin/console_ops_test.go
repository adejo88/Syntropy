package platformadmin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

func TestPlatformAuditVerifyEmailsAndResetMFA(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	h := NewHandler(app, tokens).WithLifecycle(Lifecycle{AppBase: "https://app.example.test", EmailEnabled: false})
	router := platformRouter(h, tokens)

	home, superID, otherID, supportID, memberID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := adminPool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id, name) VALUES ($1,'Ops Home')`, home)
	// First flagged admin is superadmin; the next defaults to support.
	exec(`INSERT INTO users(id, email, password_hash, is_platform_admin) VALUES ($1,'ops-super@example.test','x',true)`, superID)
	exec(`INSERT INTO users(id, email, password_hash, is_platform_admin) VALUES ($1,'ops-support@example.test','x',true)`, supportID)
	exec(`INSERT INTO users(id, email, password_hash, is_platform_admin, platform_role) VALUES ($1,'ops-other@example.test','x',true,'superadmin')`, otherID)
	exec(`INSERT INTO users(id, email, password_hash) VALUES ($1,'ops-member@example.test','x')`, memberID)
	exec(`INSERT INTO org_members(org_id, user_id, role, status, joined_at) VALUES ($1,$2,'owner','active',now()),($1,$3,'admin','active',now()),($1,$4,'admin','active',now()),($1,$5,'cashier','active',now())`,
		home, superID, otherID, supportID, memberID)

	issue := func(id uuid.UUID, email string) string {
		tok, _, err := tokens.IssueAccessFull(id, home, auth.RoleOwner, email, "member", true)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	sup := issue(superID, "ops-super@example.test")
	ro := issue(supportID, "ops-support@example.test")

	// Chain verify is a read: support can call it, and a fresh database is intact.
	rec := getRec(router, "/v1/platform/audit-logs/verify", ro)
	if rec.Code != 200 {
		t.Fatalf("verify %d %s", rec.Code, rec.Body.String())
	}
	var chain struct {
		OK     bool    `json:"ok"`
		Total  int64   `json:"total"`
		Broken int64   `json:"broken"`
		First  *string `json:"first_broken"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &chain); err != nil || !chain.OK || chain.Broken != 0 {
		t.Fatalf("verify body %s err=%v", rec.Body.String(), err)
	}

	// Email log: disabled flag, pagination, no body or invite link.
	for i := 0; i < 3; i++ {
		exec(`INSERT INTO platform_emails (kind, org_id, to_email, subject, template, status, created_by)
			VALUES ('owner_invite', $1, $2, 'Invite', 'owner_invite.v1', 'queued', $3)`,
			home, "owner"+string(rune('a'+i))+"@example.test", superID)
	}
	exec(`INSERT INTO platform_emails (kind, org_id, to_email, subject, body_text, template, status, created_by)
		VALUES ('password_reset', $1, 'reset@example.test', 'Reset', 'https://app.example.test/set-password?t=SECRETTOKEN', 'password_reset.v1', 'failed', $2)`,
		home, superID)
	rec = getRec(router, "/v1/platform/emails?limit=2&offset=0", ro)
	var page struct {
		Emails       []map[string]any `json:"emails"`
		Total        int64            `json:"total"`
		Limit        int              `json:"limit"`
		Offset       int              `json:"offset"`
		EmailEnabled bool             `json:"email_enabled"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("emails parse %s", rec.Body.String())
	}
	if rec.Code != 200 || page.EmailEnabled || page.Total != 4 || page.Limit != 2 || len(page.Emails) != 2 {
		t.Fatalf("emails page: %d %+v body=%s", rec.Code, page, rec.Body.String())
	}
	raw := rec.Body.String()
	if strings.Contains(raw, "set-password") || strings.Contains(raw, "SECRETTOKEN") || strings.Contains(raw, "body_text") {
		t.Fatalf("email log leaked a body or link: %s", raw)
	}
	h.svc.life.EmailEnabled = true
	rec = getRec(router, "/v1/platform/emails?status=failed", ro)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"email_enabled":true`) && !strings.Contains(rec.Body.String(), `"email_enabled": true`) {
		t.Fatalf("enabled flag: %s", rec.Body.String())
	}
	if c := getRec(router, "/v1/platform/emails?status=bogus", ro).Code; c != 400 {
		t.Fatalf("bad status %d", c)
	}

	// MFA reset: seed secrets on two superadmins.
	exec(`UPDATE users SET totp_ciphertext='x', totp_dek='y', totp_enabled_at=now() WHERE id IN ($1,$2)`, superID, otherID)
	path := "/v1/platform/admins/" + otherID.String() + "/mfa/reset"
	if c := postRec(router, path, ro, `{}`).Code; c != 403 {
		t.Fatalf("support reset %d", c)
	}
	self := postRec(router, "/v1/platform/admins/"+superID.String()+"/mfa/reset", sup, `{}`)
	if self.Code != 409 || !strings.Contains(self.Body.String(), "CANNOT_RESET_OWN_MFA") {
		t.Fatalf("self reset %d %s", self.Code, self.Body.String())
	}
	rec = postRec(router, path, sup, `{}`)
	if rec.Code != 200 {
		t.Fatalf("reset %d %s", rec.Code, rec.Body.String())
	}
	var enabled *time.Time
	var cipher []byte
	if err := adminPool.QueryRow(ctx, `SELECT totp_ciphertext, totp_enabled_at FROM users WHERE id=$1`, otherID).Scan(&cipher, &enabled); err != nil {
		t.Fatal(err)
	}
	if len(cipher) != 0 || enabled != nil {
		t.Fatalf("secret still present cipher=%d enabled=%v", len(cipher), enabled)
	}
	var n int
	_ = adminPool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='platform.mfa_reset' AND actor_user_id=$1 AND entity_id=$2`, superID, otherID).Scan(&n)
	if n != 1 {
		t.Fatalf("reset audit %d", n)
	}
	if c := postRec(router, path, sup, `{}`).Code; c != 409 {
		t.Fatalf("not enrolled %d", c)
	}
	if c := postRec(router, "/v1/platform/admins/"+memberID.String()+"/mfa/reset", sup, `{}`).Code; c != 404 {
		t.Fatalf("not admin %d", c)
	}
	// The actor's own MFA is unchanged.
	if err := adminPool.QueryRow(ctx, `SELECT totp_enabled_at FROM users WHERE id=$1`, superID).Scan(&enabled); err != nil || enabled == nil {
		t.Fatalf("actor MFA should remain: %v %v", enabled, err)
	}
}
