//go:build authula

package authula

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/internal/identity/local"
	"github.com/salanium/syntropy/services/api/migrations"
)

const phaseEPassword = "ProofFixture-Password-9f3c"

// TestPhaseERollbackDrill is the disposable rollback proof. It is excluded
// from the default test run. SYNTROPY_PHASE_E_ADMIN_URL must be a loopback
// Postgres on port 54331. The container name used for the schema dump is
// phase-e-pg.
func TestPhaseERollbackDrill(t *testing.T) {
	adminURL := os.Getenv("SYNTROPY_PHASE_E_ADMIN_URL")
	if adminURL == "" {
		t.Skip("SYNTROPY_PHASE_E_ADMIN_URL is unset")
	}
	if err := guardPhaseE(adminURL); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AUTHULA_DATABASE_URL", "")
	t.Setenv("AUTHULA_SECRET", "")
	t.Setenv("AUTHULA_SECRETS", "")
	t.Setenv("AUTHULA_BASE_URL", "")

	adminParsed, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal("phase e admin url")
	}
	password, _ := adminParsed.User.Password()
	user := adminParsed.User.Username()
	if user == "" || password == "" {
		t.Fatal("phase e admin url has no user")
	}
	ctx := context.Background()
	admin := phaseEPool(t, phaseEURL(adminParsed, "postgres", ""))
	t.Cleanup(admin.Close)
	for _, name := range []string{"phase_e_app_test", "phase_e_auth_proof", "phase_e_restore_proof"} {
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Fatal(phaseEScrub(err, password))
		}
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE phase_e_app_test"); err != nil {
		t.Fatal(phaseEScrub(err, password))
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE phase_e_auth_proof"); err != nil {
		t.Fatal(phaseEScrub(err, password))
	}
	if _, err := admin.Exec(ctx, "ALTER DATABASE phase_e_auth_proof SET search_path TO authula"); err != nil {
		t.Fatal(phaseEScrub(err, password))
	}

	appDSN := phaseEURL(adminParsed, "phase_e_app_test", "")
	authDSN := phaseEURL(adminParsed, "phase_e_auth_proof", "-csearch_path=authula")
	if err := GuardDSN(authDSN, appDSN); err != nil {
		t.Fatal(err)
	}
	app := phaseEPool(t, appDSN)
	t.Cleanup(app.Close)
	applyPhaseESchema(t, app)
	appPublicBefore := phaseEPublicTables(t, admin, "phase_e_app_test")

	secretRaw := make([]byte, 32)
	if _, err := rand.Read(secretRaw); err != nil {
		t.Fatal(err)
	}
	secret := base64.StdEncoding.EncodeToString(secretRaw)
	const issuer = "http://127.0.0.1:8080/authula"
	opened, err := Open(ctx, OpenConfig{
		DSN:        authDSN,
		AppDSN:     appDSN,
		Secret:     secret,
		BaseURL:    "http://127.0.0.1:8080",
		BasePath:   "/authula",
		Issuer:     issuer,
		Audience:   "authula",
		AccessTTL:  15 * time.Minute,
		RefreshTTL: 168 * time.Hour,
	})
	if err != nil {
		t.Fatal(phaseEScrub(err, password))
	}
	t.Cleanup(func() { _ = opened.Close() })
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "ALTER DATABASE phase_e_auth_proof ALLOW_CONNECTIONS true")
	})

	accessSecret := []byte("0123456789abcdef0123456789abcdef")
	refreshSecret := []byte("abcdef0123456789abcdef0123456789")
	tokens := auth.NewTokenService(accessSecret, refreshSecret, 15*time.Minute, 168*time.Hour).
		WithIssuerAudience("syntropy", "syntropy-api")
	authSvc := auth.NewService(app, tokens)
	orgID := uuid.New()
	if _, err := app.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'Phase E')`, orgID); err != nil {
		t.Fatal(phaseEScrub(err, password))
	}
	linkedID := insertPhaseEUser(t, app, "linked@phase-e.test", orgID)
	unlinkedID := insertPhaseEUser(t, app, "unlinked@phase-e.test", orgID)
	subject, code, err := opened.signUp(ctx, "linked@phase-e.test", "Linked", phaseEPassword)
	if err != nil || code >= 400 || subject == "" {
		t.Fatalf("sign-up code %d err %v", code, phaseEScrub(err, password))
	}
	verifyToken, ok := opened.waitVerify("linked@phase-e.test", 2*time.Second)
	if !ok {
		t.Fatal("verification token missing")
	}
	if code, err = opened.verifyEmail(ctx, verifyToken); err != nil || code >= 400 {
		t.Fatalf("verify code %d", code)
	}
	if _, err := app.Exec(ctx, `INSERT INTO identity_links (user_id, provider, subject) VALUES ($1, 'authula', $2)`, linkedID, subject); err != nil {
		t.Fatal(phaseEScrub(err, password))
	}

	links := NewPGLinks(app)
	flagOn := identity.NewDispatch(identity.DispatchConfig{
		Local:         local.New(authSvc, tokens),
		Authula:       New(opened, links),
		Links:         links,
		Users:         local.NewUsers(app),
		LocalIssuer:   "syntropy",
		AuthulaIssuer: issuer,
		UseAuthula:    true,
	})
	linkedSess := phaseELogin(t, flagOn, "linked@phase-e.test")
	if jwtAlg(linkedSess.AccessToken) != "EdDSA" || linkedSess.Principal.UserID != linkedID || linkedSess.Principal.Typ != "member" {
		t.Fatalf("linked alg %s typ %s", jwtAlg(linkedSess.AccessToken), linkedSess.Principal.Typ)
	}
	if _, err := flagOn.Login(ctx, identity.LoginCommand{Email: "unlinked@phase-e.test", Password: phaseEPassword}); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal(phaseEScrub(err, password))
	}
	agent, _, err := tokens.IssueAccessTyped(unlinkedID, orgID, auth.RoleViewer, "unlinked@phase-e.test", "agent")
	if err != nil {
		t.Fatal(err)
	}
	if jwtAlg(agent) != "HS256" {
		t.Fatal("agent token is not HS256")
	}

	sourceKeyLen := phaseEKeyLen(t, admin, "phase_e_auth_proof")
	dump := phaseEDump(t, user, password)
	restoredKeyLen := phaseERestore(t, admin, user, password, dump)
	if sourceKeyLen == 0 || restoredKeyLen != sourceKeyLen {
		t.Fatalf("jwks private_key length source %d restored %d", sourceKeyLen, restoredKeyLen)
	}
	if n := phaseEPublicAuthTables(t, admin, "phase_e_auth_proof"); n != 0 {
		t.Fatalf("public authula tables %d", n)
	}
	if got := phaseEPublicTables(t, admin, "phase_e_app_test"); got != appPublicBefore {
		t.Fatalf("application public schema changed")
	}
	if _, err := os.Stat(dump); !os.IsNotExist(err) {
		t.Fatal("temp dump was not deleted")
	}

	if _, err := admin.Exec(ctx, "ALTER DATABASE phase_e_auth_proof ALLOW_CONNECTIONS false"); err != nil {
		t.Fatal(phaseEScrub(err, password))
	}
	if _, err := admin.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'phase_e_auth_proof' AND pid <> pg_backend_pid()`); err != nil {
		t.Fatal(phaseEScrub(err, password))
	}
	_, err = flagOn.Login(ctx, identity.LoginCommand{Email: "linked@phase-e.test", Password: phaseEPassword})
	if !errors.Is(err, identity.ErrProviderUnavailable) || strings.Contains(err.Error(), "dial") || strings.Contains(err.Error(), phaseEPassword) {
		t.Fatal(phaseEScrub(err, password))
	}
	if _, err := flagOn.Login(ctx, identity.LoginCommand{Email: "unlinked@phase-e.test", Password: phaseEPassword}); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal(phaseEScrub(err, password))
	}
	agentPrincipal, err := flagOn.ValidateAccess(ctx, agent)
	if err != nil || agentPrincipal.Typ != "agent" {
		t.Fatalf("agent during outage %+v %v", agentPrincipal, phaseEScrub(err, password))
	}
	if _, err := flagOn.ValidateAccess(ctx, linkedSess.AccessToken); !errors.Is(err, identity.ErrProviderUnavailable) || strings.Contains(err.Error(), "dial") {
		t.Fatal(phaseEScrub(err, password))
	}

	if _, err := admin.Exec(ctx, "ALTER DATABASE phase_e_auth_proof ALLOW_CONNECTIONS true"); err != nil {
		t.Fatal(phaseEScrub(err, password))
	}
	_ = opened.Close()
	rolled := identity.NewDispatch(identity.DispatchConfig{
		Local:         local.New(authSvc, tokens),
		Links:         links,
		Users:         local.NewUsers(app),
		LocalIssuer:   "syntropy",
		AuthulaIssuer: issuer,
	})
	if _, err := rolled.Login(ctx, identity.LoginCommand{Email: "linked@phase-e.test", Password: phaseEPassword}); !errors.Is(err, identity.ErrProviderUnavailable) {
		t.Fatal(phaseEScrub(err, password))
	}
	var linksLeft int
	if err := app.QueryRow(ctx, `SELECT count(*) FROM identity_links WHERE provider = 'authula' AND user_id = $1`, linkedID).Scan(&linksLeft); err != nil || linksLeft != 1 {
		t.Fatalf("identity_links %d err %v", linksLeft, phaseEScrub(err, password))
	}
	if _, err := rolled.ValidateAccess(ctx, linkedSess.AccessToken); !errors.Is(err, identity.ErrProviderUnavailable) {
		t.Fatal(phaseEScrub(err, password))
	}
	if _, err := rolled.Refresh(ctx, identity.RefreshCommand{RefreshToken: linkedSess.RefreshToken}); err == nil || strings.Contains(err.Error(), phaseEPassword) {
		t.Fatal("authula refresh was accepted after rollback")
	}

	var hashCols int
	if err := app.QueryRow(ctx, `
		SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'users' AND column_name = 'password_hash'`).Scan(&hashCols); err != nil || hashCols != 0 {
		t.Fatalf("users.password_hash columns %d err %v", hashCols, phaseEScrub(err, password))
	}
}

func guardPhaseE(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return errors.New("phase e admin url must be a postgres url")
	}
	switch u.Hostname() {
	case "127.0.0.1", "localhost", "::1":
	default:
		return errors.New("phase e admin url is not loopback")
	}
	if u.Port() != "54331" {
		return errors.New("phase e admin url uses a refused port")
	}
	return nil
}

func phaseEURL(admin *url.URL, database, options string) string {
	u := *admin
	u.Path = "/" + database
	q := url.Values{}
	q.Set("sslmode", "disable")
	if options != "" {
		q.Set("options", options)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func phaseEPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal("phase e pool")
	}
	return pool
}

func applyPhaseESchema(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DO $$ BEGIN
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_migrate') THEN CREATE ROLE syntropy_migrate NOLOGIN; END IF;
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN CREATE ROLE syntropy_app NOLOGIN; END IF;
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN CREATE ROLE syntropy_worker NOLOGIN; END IF;
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_radius') THEN CREATE ROLE syntropy_radius NOLOGIN; END IF;
	END $$`); err != nil {
		t.Fatal(err)
	}
	files, err := migrations.FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var ups []string
	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".up.sql") {
			ups = append(ups, file.Name())
		}
	}
	sort.Strings(ups)
	for _, file := range ups {
		script, err := migrations.FS.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(script)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	if _, err := pool.Exec(ctx, `DO $$ DECLARE r record; BEGIN
		FOR r IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' LOOP
			EXECUTE format('ALTER TABLE public.%I OWNER TO syntropy_migrate', r.tablename);
		END LOOP;
	END $$`); err != nil {
		t.Fatal(err)
	}
}

func insertPhaseEUser(t *testing.T, pool *pgxpool.Pool, email string, orgID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO users (email) VALUES ($1) RETURNING id`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `INSERT INTO org_members (org_id, user_id, role, status, joined_at) VALUES ($1, $2, 'owner', 'active', now())`, orgID, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func phaseELogin(t *testing.T, provider identity.Provider, email string) identity.Session {
	t.Helper()
	sess, err := provider.Login(context.Background(), identity.LoginCommand{Email: email, Password: phaseEPassword})
	if err != nil || sess.AccessToken == "" {
		t.Fatal(phaseEScrub(err, phaseEPassword))
	}
	if strings.Contains(sess.AccessToken, phaseEPassword) {
		t.Fatal("access token contained the password")
	}
	return sess
}

func phaseEDump(t *testing.T, user, password string) string {
	t.Helper()
	cmd := exec.Command("docker", "exec", "-e", "PGPASSWORD="+password, "phase-e-pg",
		"pg_dump", "-U", user, "-d", "phase_e_auth_proof", "--schema=authula", "--no-owner", "--no-privileges")
	out, err := cmd.Output()
	if err != nil || !bytes.Contains(out, []byte("private_key")) || !bytes.Contains(out, []byte("authula")) {
		t.Fatal("authula schema dump failed")
	}
	path := filepath.Join(t.TempDir(), "authula.dump")
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func phaseERestore(t *testing.T, admin *pgxpool.Pool, user, password, dumpPath string) int {
	t.Helper()
	if _, err := admin.Exec(context.Background(), "CREATE DATABASE phase_e_restore_proof"); err != nil {
		t.Fatal(phaseEScrub(err, password))
	}
	dump, err := os.ReadFile(dumpPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("docker", "exec", "-i", "-e", "PGPASSWORD="+password, "phase-e-pg",
		"psql", "-U", user, "-d", "phase_e_restore_proof", "-v", "ON_ERROR_STOP=1")
	cmd.Stdin = bytes.NewReader(dump)
	if err := cmd.Run(); err != nil {
		t.Fatal("authula schema restore failed")
	}
	if err := os.Remove(dumpPath); err != nil {
		t.Fatal(err)
	}
	return phaseEKeyLen(t, admin, "phase_e_restore_proof")
}

func phaseEKeyLen(t *testing.T, admin *pgxpool.Pool, database string) int {
	t.Helper()
	return phaseEQueryInt(t, admin, database, `SELECT coalesce(max(length(private_key)), 0) FROM authula.jwks`)
}

func phaseEPublicTables(t *testing.T, admin *pgxpool.Pool, database string) string {
	t.Helper()
	cfg := admin.Config().Copy()
	cfg.ConnConfig.Database = database
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal("phase e public tables")
	}
	defer pool.Close()
	rows, err := pool.Query(context.Background(), `
		SELECT c.relname
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind = 'r'
		ORDER BY 1`)
	if err != nil {
		t.Fatal("phase e public tables")
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal("phase e public tables")
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal("phase e public tables")
	}
	return strings.Join(names, ",")
}

func phaseEPublicAuthTables(t *testing.T, admin *pgxpool.Pool, database string) int {
	t.Helper()
	return phaseEQueryInt(t, admin, database, `
		SELECT count(*)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind = 'r'
		  AND c.relname IN ('users', 'sessions', 'jwks', 'accounts', 'verifications')`)
}

func phaseEQueryInt(t *testing.T, admin *pgxpool.Pool, database, query string) int {
	t.Helper()
	cfg := admin.Config().Copy()
	cfg.ConnConfig.Database = database
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal("phase e query")
	}
	defer pool.Close()
	var n int
	if err := pool.QueryRow(context.Background(), query).Scan(&n); err != nil {
		t.Fatal("phase e query failed")
	}
	return n
}

func jwtAlg(raw string) string {
	tok, _, err := jwt.NewParser().ParseUnverified(raw, jwt.MapClaims{})
	if err != nil || tok == nil {
		return ""
	}
	alg, _ := tok.Header["alg"].(string)
	return alg
}

func phaseEScrub(err error, secret string) string {
	if err == nil {
		return ""
	}
	msg := scrub(err.Error())
	if secret != "" {
		msg = strings.ReplaceAll(msg, secret, "redacted")
	}
	msg = strings.ReplaceAll(msg, phaseEPassword, "redacted")
	return msg
}
