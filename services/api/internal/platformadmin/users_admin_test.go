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

type revokeSpy struct {
	ids []uuid.UUID
}

func (s *revokeSpy) RevokeUser(_ context.Context, id uuid.UUID) error {
	s.ids = append(s.ids, id)
	return nil
}

func TestPlatformUserLockResetRevoke(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	spy := &revokeSpy{}
	h := NewHandler(app, tokens).WithLifecycle(Lifecycle{AppBase: "https://app.example.test"}).WithStaffSessions(spy)
	router := platformRouter(h, tokens)

	home, superID, supportID, userID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := adminPool.Exec(ctx, q, args...); err != nil {
			t.Fatal(q, err)
		}
	}
	exec(`INSERT INTO organizations(id, name) VALUES ($1,'Users Home')`, home)
	exec(`INSERT INTO users(id, email, is_platform_admin, platform_role) VALUES
		($1,'u-super@example.test',true,'superadmin'),($2,'u-support@example.test',true,'support')`, superID, supportID)
	exec(`INSERT INTO users(id, email) VALUES ($1,'tenant@example.test')`, userID)
	exec(`INSERT INTO org_members(org_id, user_id, role, status, joined_at) VALUES ($1,$2,'owner','active',now())`, home, userID)
	tok := func(id uuid.UUID, email string) string {
		s, _, _ := tokens.IssueAccessFull(id, home, auth.RoleOwner, email, "member", true)
		return s
	}
	sup, ro := tok(superID, "u-super@example.test"), tok(supportID, "u-support@example.test")
	base := "/v1/platform/users/" + userID.String()

	// FR-53: search is audited with a hash, never the query text.
	if rec := getRec(router, "/v1/platform/users?q=tenant@", ro); rec.Code != 200 || !strings.Contains(rec.Body.String(), "tenant@example.test") {
		t.Fatalf("search %d %s", rec.Code, rec.Body.String())
	}
	var meta string
	_ = adminPool.QueryRow(ctx, `SELECT metadata::text FROM audit_logs WHERE action='platform.user_search' AND actor_user_id=$1`, supportID).Scan(&meta)
	if !strings.Contains(meta, "query_sha256") || strings.Contains(meta, "tenant@") {
		t.Fatalf("search audit %q", meta)
	}

	if c := postRec(router, base+"/lock", ro, `{"reason":"abuse report"}`).Code; c != 403 {
		t.Fatalf("support lock %d", c)
	}
	if c := postRec(router, base+"/lock", sup, `{"reason":"x"}`).Code; c != 400 {
		t.Fatalf("short reason %d", c)
	}
	if c := postRec(router, "/v1/platform/users/"+superID.String()+"/lock", sup, `{"reason":"testing self"}`).Code; c != 409 {
		t.Fatalf("self lock %d", c)
	}
	if c := postRec(router, base+"/lock", sup, `{"reason":"abuse report"}`).Code; c != 200 {
		t.Fatalf("lock %d", c)
	}
	if len(spy.ids) != 1 || spy.ids[0] != userID {
		t.Fatalf("lock revoke %v", spy.ids)
	}
	var status string
	if err := adminPool.QueryRow(ctx, `SELECT status FROM users WHERE id=$1`, userID).Scan(&status); err != nil || status != "disabled" {
		t.Fatalf("status %s %v", status, err)
	}
	if c := postRec(router, base+"/unlock", sup, `{"reason":"cleared"}`).Code; c != 200 {
		t.Fatalf("unlock %d", c)
	}
	if c := postRec(router, base+"/unlock", sup, `{"reason":"cleared"}`).Code; c != 409 {
		t.Fatalf("double unlock %d", c)
	}

	rec := postRec(router, base+"/sessions/revoke", sup, `{}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"sessions_revoked":0`) || len(spy.ids) != 2 || spy.ids[1] != userID {
		t.Fatalf("revoke %d %s spy %v", rec.Code, rec.Body.String(), spy.ids)
	}

	// FR-55 reset link: shown once, old password still works, single use.
	rec = postRec(router, base+"/password-reset", sup, `{}`)
	var reset struct {
		Delivery string `json:"delivery"`
		ResetURL string `json:"reset_url"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &reset)
	if rec.Code != 200 || reset.Delivery != "console_link" || !strings.HasPrefix(reset.ResetURL, "https://app.example.test/set-password?t=") {
		t.Fatalf("reset %d %s", rec.Code, rec.Body.String())
	}
	raw := strings.TrimPrefix(reset.ResetURL, "https://app.example.test/set-password?t=")
	sync := &recordingPassword{}
	if err := CompleteSetup(ctx, app, raw, "tenant-password-2", sync); err != nil || sync.password != "tenant-password-2" || strings.HasPrefix(sync.password, "$2") {
		t.Fatalf("setup %v password recorded", err)
	}
	if err := CompleteSetup(ctx, app, raw, "tenant-password-3", sync); err == nil {
		t.Fatal("reset link must be single use")
	}
	// No reset links for platform admins: one superadmin must not be able to
	// take over another (or a support admin) through an on-screen link.
	for _, target := range []uuid.UUID{supportID, superID} {
		rec = postRec(router, "/v1/platform/users/"+target.String()+"/password-reset", sup, `{}`)
		if rec.Code != 409 || !strings.Contains(rec.Body.String(), "PLATFORM_ADMIN_TARGET") || strings.Contains(rec.Body.String(), "set-password") {
			t.Fatalf("admin reset %d %s", rec.Code, rec.Body.String())
		}
	}
	var refused int
	_ = adminPool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action='platform.user_password_reset_refused'`).Scan(&refused)
	if refused != 2 {
		t.Fatalf("refused audits %d", refused)
	}
	// Email mode queues and hides the link.
	h.svc.life.EmailEnabled = true
	rec = postRec(router, base+"/password-reset", sup, `{}`)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "set-password") {
		t.Fatalf("email reset %s", rec.Body.String())
	}
	var queued int
	_ = adminPool.QueryRow(ctx, `SELECT count(*) FROM platform_emails WHERE kind='password_reset' AND user_id=$1 AND status='queued'`, userID).Scan(&queued)
	if queued != 1 {
		t.Fatalf("queued resets %d", queued)
	}
	for _, a := range []string{"platform.user_lock", "platform.user_unlock", "platform.user_sessions_revoke", "platform.user_password_reset_issued"} {
		var n int
		_ = adminPool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action=$1`, a).Scan(&n)
		if n == 0 {
			t.Fatalf("missing audit %s", a)
		}
	}
}
