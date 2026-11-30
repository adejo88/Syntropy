package customeraccounts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/customeraccess"
	"github.com/salanium/syntropy/services/api/internal/platform/db"
	"github.com/salanium/syntropy/services/api/internal/restore"
	"github.com/salanium/syntropy/services/api/migrations"
)

var migrateOnce sync.Once
var migrateErr error

func testDB(t *testing.T) *pgxpool.Pool {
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
	migrateOnce.Do(func() { migrateErr = db.RunMigrations(dsn, migrations.FS, ".") })
	if migrateErr != nil {
		t.Fatal(migrateErr)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type fixture struct {
	org, router, pkg uuid.UUID
	slug             string
}

func seed(t *testing.T, pool *pgxpool.Pool) fixture {
	t.Helper()
	f := fixture{org: uuid.New(), router: uuid.New(), pkg: uuid.New()}
	f.slug = "accounts-" + f.router.String()
	site := uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(context.Background(), q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organizations(id,name) VALUES($1,'Account test')`, f.org)
	exec(`INSERT INTO sites(id,org_id,name) VALUES($1,$2,'Account site')`, site, f.org)
	exec(`INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'Account router',$4,$4)`, f.router, f.org, site, f.slug)
	exec(`INSERT INTO packages(id,org_id,name,price_kobo,duration_sec,rate_limit) VALUES($1,$2,'One hour',10000,3600,'1M/1M')`, f.pkg, f.org)
	exec(`INSERT INTO customer_account_settings(org_id,registration_enabled,purchases_enabled) VALUES($1,true,true)`, f.org)
	return f
}

const goodPassword = "a memorable customer passphrase"

func register(t *testing.T, s *Service, f fixture, phone string) (string, customeraccess.Principal) {
	t.Helper()
	raw, p, err := s.authenticate(context.Background(), f.org, phone, goodPassword, "test browser", "127.0.0.1", true)
	if err != nil {
		t.Fatal(err)
	}
	return raw, p
}
func intent(t *testing.T, pool *pgxpool.Pool, f fixture, owner any) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(), `INSERT INTO payment_intents(id,org_id,router_id,package_id,amount_kobo,package_snapshot,paystack_reference,status,payment_intent_expires_at,customer_account_id,phone) VALUES($1,$2,$3,$4,10000,'{}',$5,'awaiting_customer_payment',now()+interval '1 hour',$6,'08012345678')`, id, f.org, f.router, f.pkg, id.String(), owner)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
func grant(t *testing.T, pool *pgxpool.Pool, f fixture, order uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(), `INSERT INTO entitlements(id,org_id,router_id,source,source_id,payment_intent_id,package_snapshot,starts_at,expires_at,status,radius_username) VALUES($1,$2,$3,'payment',$4,$4,'{}',now(),now()+interval '1 hour','pending_fulfillment',$5)`, id, f.org, f.router, order, "e_"+id.String())
	if err != nil {
		t.Fatal(err)
	}
	return id
}
func TestOwnershipClaimAndLateFulfillment(t *testing.T) {
	pool := testDB(t)
	s := NewService(pool)
	f := seed(t, pool)
	_, a := register(t, s, f, "08012345678")
	_, b := register(t, s, f, "08012345679")
	guest := intent(t, pool, f, nil)
	oldGrant := grant(t, pool, f, guest)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := NewClaim(ctx, tx, f.org, guest)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = s.claim(ctx, a, "a phone number is not proof"); !errors.Is(err, customeraccess.ErrDenied) {
		t.Fatal("weak claim accepted", err)
	}
	// Concurrent competing claimants: one account wins, with no ownership split.
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, p := range []customeraccess.Principal{a, b} {
		wg.Add(1)
		go func(p customeraccess.Principal) { defer wg.Done(); errs <- s.claim(ctx, p, raw) }(p)
	}
	wg.Wait()
	close(errs)
	success := 0
	for e := range errs {
		if e == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("wanted one claimant, got %d", success)
	}
	var owner uuid.UUID
	if err = pool.QueryRow(ctx, `SELECT customer_account_id FROM payment_intents WHERE id=$1`, guest).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	winner := a
	loser := b
	if owner == b.AccountID {
		winner = b
		loser = a
	}
	if err = s.claim(ctx, winner, raw); err != nil {
		t.Fatal("owner replay failed", err)
	}
	if _, err = pool.Exec(ctx, `UPDATE entitlements SET source='grace',status='revoked' WHERE id=$1`, oldGrant); err != nil {
		t.Fatal(err)
	}
	lateGrant := grant(t, pool, f, guest)
	for _, id := range []uuid.UUID{oldGrant, lateGrant} {
		if err = customeraccess.Check(ctx, pool, "entitlement", id); !errors.Is(err, customeraccess.ErrDenied) {
			t.Fatal("anonymous access permitted")
		}
		if err = customeraccess.Check(customeraccess.WithPrincipal(ctx, loser), pool, "entitlement", id); !errors.Is(err, customeraccess.ErrDenied) {
			t.Fatal("wrong account permitted")
		}
		if err = customeraccess.Check(customeraccess.WithPrincipal(ctx, winner), pool, "entitlement", id); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `UPDATE entitlements SET customer_account_id=$2 WHERE id=$1`, id, loser.AccountID); err == nil {
			t.Fatal("ownership transferred")
		}
	}
	other := seed(t, pool)
	if _, err = pool.Exec(ctx, `UPDATE payment_intents SET customer_account_id=$2 WHERE id=$1`, intent(t, pool, other, nil), winner.AccountID); err == nil {
		t.Fatal("cross org ownership accepted")
	}
	// Registering the CRM phone never claimed anything before the explicit claim.
	historic := intent(t, pool, f, nil)
	if err = customeraccess.Check(ctx, pool, "intent", historic); err != nil {
		t.Fatal("historical guest order was attached by phone")
	}
}
func TestSessionsAndPasswordRevocation(t *testing.T) {
	pool := testDB(t)
	s := NewService(pool)
	f := seed(t, pool)
	raw, p := register(t, s, f, "08012345678")
	ctx := context.Background()
	if _, err := s.session(ctx, raw); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.authenticate(ctx, f.org, "+2348012345678", goodPassword, "", "ip", true); !errors.Is(err, errConflict) {
		t.Fatal("duplicate signup reset account", err)
	}
	if err := s.secureChange(ctx, p, "password", "wrong", goodPassword, uuid.Nil); !errors.Is(err, errCredentials) {
		t.Fatal("password change accepted without old password")
	}
	if err := s.secureChange(ctx, p, "password", goodPassword, "a better memorable customer passphrase", uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.session(ctx, raw); err == nil {
		t.Fatal("old session survived password change")
	}
	raw2, p2, err := s.authenticate(ctx, f.org, "08012345678", "a better memorable customer passphrase", "", "ip", false)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.secureChange(ctx, p2, "logout", "", "", uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if _, err = s.session(ctx, raw2); err == nil {
		t.Fatal("logout session survived")
	}
	var broken int
	if err = pool.QueryRow(ctx, `SELECT broken FROM audit_chain_verify()`).Scan(&broken); err != nil || broken != 0 {
		t.Fatal("account audit broke chain", broken, err)
	}
}
func TestHTTPAuthCSRFAndTenantIsolation(t *testing.T) {
	pool := testDB(t)
	s := NewService(pool)
	f := seed(t, pool)
	other := seed(t, pool)
	h := NewHandler(s, "https://portal.test")
	r := chi.NewRouter()
	r.Use(h.Optional)
	r.Route("/v1", h.Routes)
	call := func(path, method string, body any, cookies []*http.Cookie, csrfValue, origin string) *httptest.ResponseRecorder {
		t.Helper()
		data, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(data))
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		req.Header.Set("X-Customer-CSRF", csrfValue)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	prefix := "/v1/portal/" + f.slug + "/account"
	w := call(prefix+"/auth-context", "GET", nil, nil, "", "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	var authContext struct {
		CSRF string `json:"csrf_token"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &authContext)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].Domain != "" {
		t.Fatal("unsafe cookie")
	}
	for _, test := range []struct{ token, origin string }{{"", "https://portal.test"}, {authContext.CSRF, "https://evil.test"}} {
		w = call(prefix+"/register", "POST", map[string]string{"phone": "08012345678", "password": goodPassword}, cookies, test.token, test.origin)
		if w.Code != 403 {
			t.Fatal("CSRF bypass", w.Code)
		}
	}
	w = call(prefix+"/register", "POST", map[string]string{"phone": "08012345678", "password": goodPassword}, cookies, authContext.CSRF, "https://portal.test")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	var sessionCookies []*http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			sessionCookies = append(sessionCookies, c)
		}
	}
	_ = json.Unmarshal(w.Body.Bytes(), &authContext)
	w = call(prefix+"/me", "GET", nil, sessionCookies, "", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), "password") {
		t.Fatal(w.Code, w.Body)
	}
	w = call("/v1/portal/"+other.slug+"/account/me", "GET", nil, sessionCookies, "", "")
	if w.Code != 403 {
		t.Fatal("cross-tenant read", w.Code)
	}
	w = call(prefix+"/logout", "POST", map[string]any{}, sessionCookies, "", "https://portal.test")
	if w.Code != 403 {
		t.Fatal("logout CSRF", w.Code)
	}
	w = call(prefix+"/logout", "POST", map[string]any{}, sessionCookies, authContext.CSRF, "https://portal.test")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	w = call(prefix+"/auth-context", "GET", nil, sessionCookies, "", "")
	if w.Code != 401 {
		t.Fatal("stale cookie silently downgraded", w.Code)
	}
}
func TestLegacyRestoreCannotBypassAccount(t *testing.T) {
	pool := testDB(t)
	s := NewService(pool)
	f := seed(t, pool)
	_, p := register(t, s, f, "08012345678")
	order := intent(t, pool, f, p.AccountID)
	id := grant(t, pool, f, order)
	ctx := context.Background()
	raw, _ := token()
	_, err := pool.Exec(ctx, `UPDATE entitlements SET status='active',restore_token_hash=$2 WHERE id=$1`, id, digest(raw))
	if err != nil {
		t.Fatal(err)
	}
	rst := restore.NewService(pool)
	if _, err = rst.Redeem(ctx, raw, ""); !errors.Is(err, customeraccess.ErrDenied) {
		t.Fatal("anonymous old restore worked", err)
	}
	if _, err = rst.LoadSession(ctx, id); !errors.Is(err, customeraccess.ErrDenied) {
		t.Fatal("anonymous credential load worked", err)
	}
	if _, err = rst.Redeem(customeraccess.WithPrincipal(ctx, p), raw, ""); err != nil {
		t.Fatal("owner restore failed", err)
	}
}
func TestRateLimitsSharedAcrossInstances(t *testing.T) {
	pool := testDB(t)
	a, b := NewService(pool), NewService(pool)
	f := seed(t, pool)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		_, _, err := a.authenticate(ctx, f.org, "08012345678", "wrong password", "", "forged ip", false)
		if !errors.Is(err, errCredentials) {
			t.Fatal(err)
		}
	}
	if _, _, err := b.authenticate(ctx, f.org, "08012345678", "wrong password", "", "different ip", false); !errors.Is(err, errLimited) {
		t.Fatal("account rate limit bypass across processes", err)
	}
}
func TestPlanHistoryPagination(t *testing.T) {
	pool := testDB(t)
	s := NewService(pool)
	f := seed(t, pool)
	_, p := register(t, s, f, "08012345678")
	for i := 0; i < 3; i++ {
		grant(t, pool, f, intent(t, pool, f, p.AccountID))
	}
	h := NewHandler(s, "https://portal.test")
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/?limit=2", nil).WithContext(customeraccess.WithPrincipal(context.Background(), p))
	h.entitlements(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	var response struct {
		Items []entitlement `json:"items"`
		Next  string        `json:"next_cursor"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Items) != 2 || response.Next == "" {
		t.Fatal("first page", w.Body)
	}
	w = httptest.NewRecorder()
	r = httptest.NewRequest("GET", fmt.Sprintf("/?limit=2&cursor=%s", response.Next), nil).WithContext(customeraccess.WithPrincipal(context.Background(), p))
	h.entitlements(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	_ = json.Unmarshal(w.Body.Bytes(), &response)
	if len(response.Items) != 1 || response.Next != "" {
		t.Fatal("second page", w.Body)
	}
}

func TestConcurrentAuditAppendUsesLockOrder(t *testing.T) {
	pool := testDB(t)
	f := seed(t, pool)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(4211)`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := pool.Exec(ctx, `INSERT INTO audit_logs(org_id,actor_type,action) VALUES($1,'system','customer_test.waiting')`, f.org)
		done <- err
	}()
	// Ensure a second INSERT has allocated its default sequence and is waiting
	// for the chain lock before the lock holder appends its own event.
	waiting := false
	for i := 0; i < 100; i++ {
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE locktype='advisory' AND objid=4211 AND NOT granted)`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("second audit insert did not reach the lock")
	}
	if _, err = tx.Exec(ctx, `INSERT INTO audit_logs(org_id,actor_type,action) VALUES($1,'system','customer_test.lock_holder')`, f.org); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	var broken int
	if err = pool.QueryRow(ctx, `SELECT broken FROM audit_chain_verify()`).Scan(&broken); err != nil || broken != 0 {
		t.Fatal("concurrent audit chain broke", broken, err)
	}
}

func TestSupportRecoveryIsSingleUseAndRevokesSessions(t *testing.T) {
	pool := testDB(t)
	s := NewService(pool)
	f := seed(t, pool)
	raw, p := register(t, s, f, "08012345678")
	ctx := context.Background()
	operator := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,email,password_hash) VALUES($1,$2,'test-only')`, operator, operator.String()+"@accounts.invalid"); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(s, "https://portal.test")
	r := chi.NewRouter()
	r.Use(h.Optional)
	r.Route("/v1", h.Routes)
	data := `{"action":"recovery","evidence_reference":"case-123: independent in-person ownership review"}`
	req := httptest.NewRequest("POST", "/support", strings.NewReader(data))
	route := chi.NewRouteContext()
	route.URLParams.Add("accountId", p.AccountID.String())
	req = req.WithContext(context.WithValue(middleware.WithPrincipal(ctx, &auth.Claims{OrgID: f.org, UserID: operator, Role: auth.RoleOwner}), chi.RouteCtxKey, route))
	w := httptest.NewRecorder()
	h.AdminChange(w, req)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	var result struct {
		Token string `json:"recovery_token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Token) != 43 {
		t.Fatal("missing reset capability", err)
	}
	if _, err := s.session(ctx, raw); err == nil {
		t.Fatal("support reset did not revoke sessions")
	}
	challenge, _ := token()
	body, _ := json.Marshal(map[string]string{"token": result.Token, "password": "newly recovered customer passphrase"})
	reset := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/v1/portal/"+f.slug+"/account/recovery/complete", bytes.NewReader(body))
		req.Header.Set("Origin", "https://portal.test")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Customer-CSRF", challenge)
		req.AddCookie(&http.Cookie{Name: challengeCookie, Value: challenge})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	if w = reset(); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if w = reset(); w.Code != 401 {
		t.Fatal("recovery token replay", w.Code)
	}
	if _, _, err := s.authenticate(ctx, f.org, "08012345678", "newly recovered customer passphrase", "", "ip", false); err != nil {
		t.Fatal("recovered account cannot sign in", err)
	}
}

func TestClosureAndSessionExpiry(t *testing.T) {
	pool := testDB(t)
	s := NewService(pool)
	f := seed(t, pool)
	raw, p := register(t, s, f, "08012345678")
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE customer_account_sessions SET last_seen_at=now()-interval '8 days' WHERE id=$1`, p.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.session(ctx, raw); err == nil {
		t.Fatal("idle-expired session accepted")
	}
	_, p, err := s.authenticate(ctx, f.org, "08012345678", goodPassword, "", "ip", false)
	if err != nil {
		t.Fatal(err)
	}
	order := intent(t, pool, f, p.AccountID)
	if err = s.secureChange(ctx, p, "close", "", "", uuid.Nil); !errors.Is(err, errActionRequired) {
		t.Fatal("closed with pending payment", err)
	}
	if _, err = pool.Exec(ctx, `UPDATE payment_intents SET status='expired',created_at=now()-interval '31 days' WHERE id=$1`, order); err != nil {
		t.Fatal(err)
	}
	if err = s.secureChange(ctx, p, "close", "", "", uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.authenticate(ctx, f.org, "08012345678", goodPassword, "", "ip", false); !errors.Is(err, errCredentials) {
		t.Fatal("closed account logged in", err)
	}
}
