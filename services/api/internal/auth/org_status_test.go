package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const liveOrgID = "506a3ec4-2337-492c-9897-8a0d213bace8"

func statusDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("CUSTOMER_ACCOUNTS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CUSTOMER_ACCOUNTS_TEST_DATABASE_URL must name a disposable migrated test database")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("refusing non-test database")
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func setOrgStatus(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, status string) {
	t.Helper()
	if id.String() == liveOrgID {
		t.Fatal("refusing to update the live organization")
	}
	tag, err := pool.Exec(context.Background(), `
		UPDATE organizations SET status = $2
		WHERE id = $1 AND id <> '506a3ec4-2337-492c-9897-8a0d213bace8'::uuid
	`, id, status)
	if err != nil {
		t.Fatal(err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("status update affected %d rows", tag.RowsAffected())
	}
}

func insertOrg(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if id.String() == liveOrgID {
		t.Fatal("fixture collided with the live organization")
	}
	if _, err := pool.Exec(context.Background(), `INSERT INTO organizations(id,name) VALUES($1,$2)`, id, name); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertUser(t *testing.T, pool *pgxpool.Pool, email, password string) uuid.UUID {
	t.Helper()
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO users(id,email,password_hash) VALUES($1,$2,$3)
	`, id, email, hash); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertMember(t *testing.T, pool *pgxpool.Pool, orgID, userID uuid.UUID, joined time.Time) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO org_members(org_id,user_id,role,status,joined_at)
		VALUES($1,$2,'owner','active',$3)
	`, orgID, userID, joined); err != nil {
		t.Fatal(err)
	}
}

func testTokens() *TokenService {
	return NewTokenService([]byte("test-access-secret-32b-minimum"), []byte("test-refresh-secret-32b-minimum"), time.Hour, 24*time.Hour)
}

type apiErr struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func decodeErr(t *testing.T, rec *httptest.ResponseRecorder) apiErr {
	t.Helper()
	var body apiErr
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestOrgStatusLoginRefreshSwitch(t *testing.T) {
	pool := statusDB(t)
	ctx := context.Background()
	svc := NewService(pool, testTokens())
	const password = "correct-horse-battery"
	now := time.Now().UTC()

	t.Run("login skips non-active and fails when none remain", func(t *testing.T) {
		older := insertOrg(t, pool, "Auth older")
		newer := insertOrg(t, pool, "Auth newer")
		email := uuid.NewString() + "@auth-status.test"
		user := insertUser(t, pool, email, password)
		insertMember(t, pool, older, user, now.Add(-time.Hour))
		insertMember(t, pool, newer, user, now)
		setOrgStatus(t, pool, newer, "suspended")

		pair, err := svc.Login(ctx, email, password, false)
		if err != nil || pair.Member.OrgID != older {
			t.Fatalf("login org=%s err=%v", pair.Member.OrgID, err)
		}
		if _, err = svc.Login(ctx, email, "wrong-password-value", false); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("wrong password: %v", err)
		}
		setOrgStatus(t, pool, older, "deleted")
		if _, err = svc.Login(ctx, email, password, false); !errors.Is(err, ErrOrgNotActive) {
			t.Fatalf("deleted and suspended: %v", err)
		}

		req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"email":"`+email+`","password":"`+password+`"}`))
		req.RemoteAddr = "192.0.2.41:1"
		rec := httptest.NewRecorder()
		NewHandler(svc).Login(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status %d", rec.Code)
		}
		body := decodeErr(t, rec)
		if body.Error.Code != "AUTH_UNAUTHORIZED" || body.Error.Message != "Invalid credentials" {
			t.Fatalf("client code %s %s", body.Error.Code, body.Error.Message)
		}
		if strings.Contains(rec.Body.String(), "ORG_NOT_ACTIVE") || strings.Contains(rec.Body.String(), password) {
			t.Fatal("login response leaked status or password")
		}
		var reason string
		if err := pool.QueryRow(ctx, `
			SELECT reason FROM audit_logs
			WHERE action = 'auth.login' AND reason = 'ORG_NOT_ACTIVE' AND metadata->>'email' = $1
			ORDER BY created_at DESC LIMIT 1
		`, email).Scan(&reason); err != nil || reason != "ORG_NOT_ACTIVE" {
			t.Fatalf("audit reason %q err=%v", reason, err)
		}
	})

	t.Run("no membership is not org status", func(t *testing.T) {
		email := uuid.NewString() + "@auth-none.test"
		insertUser(t, pool, email, password)
		if _, err := svc.Login(ctx, email, password, false); !errors.Is(err, ErrMemberInactive) {
			t.Fatalf("no membership: %v", err)
		}
	})

	t.Run("refresh fails closed and keeps the token", func(t *testing.T) {
		org := insertOrg(t, pool, "Auth refresh")
		email := uuid.NewString() + "@auth-refresh.test"
		user := insertUser(t, pool, email, password)
		insertMember(t, pool, org, user, now)
		pair, err := svc.Login(ctx, email, password, false)
		if err != nil || pair.RefreshToken == "" {
			t.Fatal(err)
		}
		setOrgStatus(t, pool, org, "suspended")
		if _, err = svc.Refresh(ctx, pair.RefreshToken, false); !errors.Is(err, ErrOrgNotActive) {
			t.Fatalf("refresh suspended: %v", err)
		}
		var n, revoked int
		if err := pool.QueryRow(ctx, `
			SELECT count(*), count(revoked_at) FROM refresh_tokens WHERE user_id = $1 AND org_id = $2
		`, user, org).Scan(&n, &revoked); err != nil || n != 1 || revoked != 0 {
			t.Fatalf("tokens=%d revoked=%d err=%v", n, revoked, err)
		}
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader(`{"refresh_token":"`+pair.RefreshToken+`"}`))
		req.RemoteAddr = "192.0.2.42:1"
		rec := httptest.NewRecorder()
		NewHandler(svc).Refresh(rec, req)
		body := decodeErr(t, rec)
		if rec.Code != http.StatusUnauthorized || body.Error.Code != "AUTH_UNAUTHORIZED" || body.Error.Message != "Invalid refresh token" {
			t.Fatalf("refresh client %d %s %s", rec.Code, body.Error.Code, body.Error.Message)
		}
		if strings.Contains(rec.Body.String(), "ORG_NOT_ACTIVE") || strings.Contains(rec.Body.String(), pair.RefreshToken) {
			t.Fatal("refresh response leaked status or token")
		}
		var reason string
		if err := pool.QueryRow(ctx, `
			SELECT reason FROM audit_logs
			WHERE action = 'auth.refresh' AND reason = 'ORG_NOT_ACTIVE'
			ORDER BY created_at DESC LIMIT 1
		`).Scan(&reason); err != nil || reason != "ORG_NOT_ACTIVE" {
			t.Fatalf("refresh audit %q err=%v", reason, err)
		}
		setOrgStatus(t, pool, org, "deleted")
		if _, err = svc.Refresh(ctx, pair.RefreshToken, false); !errors.Is(err, ErrOrgNotActive) {
			t.Fatalf("refresh deleted: %v", err)
		}
	})
}
