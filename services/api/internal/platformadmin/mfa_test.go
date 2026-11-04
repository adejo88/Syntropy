package platformadmin

import (
	"context"
	"encoding/base32"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/kms"
)

func TestPlatformMFAEnrollLoginDisable(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	p, err := kms.NewLocalProvider(make([]byte, 32), "mfa-test", 1)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(app, tokens).WithKMS(p)
	router := platformRouter(h, tokens)
	home, uid := uuid.New(), uuid.New()
	hash, _ := auth.HashPassword("mfa-password-1")
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organizations(id, name) VALUES ($1,'MFA Home')`, []any{home}},
		{`INSERT INTO users(id, email, password_hash, is_platform_admin) VALUES ($1,'mfa@example.test',$2,true)`, []any{uid, hash}},
		{`INSERT INTO org_members(org_id, user_id, role, status, joined_at) VALUES ($1,$2,'owner','active',now())`, []any{home, uid}},
	} {
		if _, err := adminPool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(q.sql, err)
		}
	}
	tok, _, _ := tokens.IssueAccessFull(uid, home, auth.RoleOwner, "mfa@example.test", "member", true)
	authSvc := auth.NewService(app, tokens).WithMFA(p)

	if _, err := authSvc.LoginCode(ctx, "mfa@example.test", "mfa-password-1", "", true); err != nil {
		t.Fatalf("login before MFA: %v", err)
	}
	var last *time.Time
	_ = adminPool.QueryRow(ctx, `SELECT last_login_at FROM users WHERE id=$1`, uid).Scan(&last)
	if last == nil {
		t.Fatal("login must record last_login_at")
	}

	rec := postRec(router, "/v1/platform/mfa/enroll", tok, `{}`)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("enroll %d %s", rec.Code, rec.Body.String())
	}
	var enr struct{ Secret string }
	_ = json.Unmarshal(rec.Body.Bytes(), &enr)
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(enr.Secret)
	if err != nil || len(raw) != 20 {
		t.Fatal("secret")
	}
	var stored []byte
	_ = adminPool.QueryRow(ctx, `SELECT totp_ciphertext FROM users WHERE id=$1`, uid).Scan(&stored)
	if len(stored) == 0 || strings.Contains(string(stored), string(raw)) {
		t.Fatal("secret must be stored encrypted")
	}
	// Pending enrollment does not gate login.
	if _, err := authSvc.LoginCode(ctx, "mfa@example.test", "mfa-password-1", "", true); err != nil {
		t.Fatalf("pending must not gate login: %v", err)
	}
	if c := postRec(router, "/v1/platform/mfa/confirm", tok, `{"code":"000000"}`).Code; c != 401 {
		t.Fatalf("wrong confirm %d", c)
	}
	now := time.Now()
	step := now.Unix() / 30
	if c := postRec(router, "/v1/platform/mfa/confirm", tok, `{"code":"`+auth.TOTPCode(raw, step-1)+`"}`).Code; c != 200 {
		t.Fatalf("confirm %d", c)
	}
	rec = getRec(router, "/v1/platform/admins", tok)
	if !strings.Contains(rec.Body.String(), `"mfa_enrolled":true`) {
		t.Fatalf("admins list: %s", rec.Body.String())
	}

	if _, err := authSvc.LoginCode(ctx, "mfa@example.test", "mfa-password-1", "", true); !errors.Is(err, auth.ErrMFARequired) {
		t.Fatalf("want MFA required, got %v", err)
	}
	// The step used to confirm cannot be replayed.
	if _, err := authSvc.LoginCode(ctx, "mfa@example.test", "mfa-password-1", auth.TOTPCode(raw, step-1), true); !errors.Is(err, auth.ErrMFAInvalid) {
		t.Fatalf("replay: %v", err)
	}
	if _, err := authSvc.LoginCode(ctx, "mfa@example.test", "mfa-password-1", auth.TOTPCode(raw, step), true); err != nil {
		t.Fatalf("login with code: %v", err)
	}
	if _, err := auth.NewService(app, tokens).LoginCode(ctx, "mfa@example.test", "mfa-password-1", auth.TOTPCode(raw, step+1), true); !errors.Is(err, auth.ErrMFAInvalid) {
		t.Fatalf("no KMS must fail closed: %v", err)
	}
	if c := postRec(router, "/v1/platform/mfa/enroll", tok, `{}`).Code; c != 409 {
		t.Fatalf("re-enroll %d", c)
	}
	if c := postRec(router, "/v1/platform/mfa/disable", tok, `{"code":"`+auth.TOTPCode(raw, step+1)+`"}`).Code; c != 200 {
		t.Fatalf("disable %d", c)
	}
	if _, err := authSvc.LoginCode(ctx, "mfa@example.test", "mfa-password-1", "", true); err != nil {
		t.Fatalf("login after disable: %v", err)
	}
	var n int
	_ = adminPool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action IN ('platform.mfa_enabled','platform.mfa_disabled') AND actor_user_id=$1`, uid).Scan(&n)
	if n != 2 {
		t.Fatalf("mfa audit rows %d", n)
	}
}
