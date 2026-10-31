package fleet

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/kms"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

const platformSecretFixture = "platform-secret-fixture"

func TestTierARenderOmitsPlatformSecret(t *testing.T) {
	if len(platformSecretFixture) < 16 || !ShouldUsePlatformRADIUS(platformSecretFixture) {
		t.Fatal("fixture must be a secret the old selector would have embedded")
	}
	const peer = "10.0.0.7"
	if peer == "10.0.0.2" || strings.Contains(peer, "10.0.0.2") {
		t.Fatal("unit render must not target the live peer")
	}
	p := fullModeParams()
	p.RadiusSecret = "org-secret-not-the-platform"
	p.RadiusHost = "203.0.113.8"
	p.RadiusSrcAddress = peer
	p.WGAllowedIP = peer + "/32"
	p.WGHubAddress = "10.0.0.1"
	rsc := RenderRSC(p)
	if strings.Contains(rsc, platformSecretFixture) {
		t.Fatal("new script contains the platform-secret fixture")
	}
	if strings.Contains(rsc, "203.0.113.8") {
		t.Fatal("tier A script still uses the public RADIUS address")
	}
	if !strings.Contains(rsc, `/radius add service=hotspot,ppp address="10.0.0.1" secret="org-secret-not-the-platform"`) ||
		!strings.Contains(rsc, "src-address="+peer) {
		t.Fatal("hotspot radius row is not the hub address and peer src-address")
	}
	if !strings.Contains(rsc, `/radius add service=login address="10.0.0.1" secret="org-secret-not-the-platform" timeout=1s comment=syntropy-coa-source`) {
		t.Fatal("syntropy-coa-source row missing or not on the org secret")
	}
	if strings.Contains(rsc, "10.0.0.2") {
		t.Fatal("new script addresses the live peer")
	}
}

func TestTierABootstrapScriptOmitsPlatformSecret(t *testing.T) {
	pool := nasTestPool(t)
	ctx := context.Background()
	if len(platformSecretFixture) < 16 || !ShouldUsePlatformRADIUS(platformSecretFixture) {
		t.Fatal("fixture must be a secret the old selector would have embedded")
	}
	const peer = "10.0.0.37"
	if peer == "10.0.0.2" || strings.HasPrefix(peer, "10.0.0.2") {
		t.Fatal("bootstrap fixture must not be the live peer")
	}
	orgID, routerID, actorID := uuid.New(), uuid.New(), uuid.New()
	if orgID.String() == liveOrgID || routerID.String() == liveRouterID {
		t.Fatal("fixture collided with the live org or router")
	}
	plain := bytesRepeat(0x41, 32)
	master := bytesRepeat(0x09, 32)
	provider, err := kms.NewLocalProvider(master, "test-key", 1)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`DELETE FROM wg_peers WHERE host(allowed_ip) = $1`, peer)
	exec(`DELETE FROM nas WHERE nasname = $1 AND nasname <> '0.0.0.0/0'`, peer)
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Script org')`, orgID)
	sealOrgRadius(t, pool, provider, orgID, plain)
	siteID := uuid.New()
	exec(`INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Site')`, siteID, orgID)
	exec(`INSERT INTO users (id, email, password_hash) VALUES ($1, $2, 'x')`, actorID, actorID.String()+"@example.com")
	nasID := testNAS(routerID)
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, wg_allowed_ip, status)
		VALUES ($1, $2, $3, 'Peer', $4, $5, $6, 'pending')`,
		routerID, orgID, siteID, "peer"+routerID.String()[:8], nasID, peer)

	hubKey := base64.StdEncoding.EncodeToString(bytesRepeat(0x21, 32))
	s := NewService(pool, provider, nil, "127.0.0.1", "127.0.0.1:51820", hubKey, "portal.test", "http://127.0.0.1").
		WithRadiusSecret(platformSecretFixture)
	if err := s.EnsurePlatformNAS(ctx); err != nil {
		t.Fatal(err)
	}
	out, err := s.Bootstrap(ctx, orgID, routerID, actorID, auth.RoleOwner, BootstrapOptions{})
	if err != nil {
		t.Fatal(err)
	}
	orgSecret := base64.RawURLEncoding.EncodeToString(plain)
	rsc := out.RSC
	if strings.Contains(rsc, platformSecretFixture) || strings.Contains(out.Radius.SecretOnce, platformSecretFixture) {
		t.Fatal("new script contains the platform-secret fixture")
	}
	if !strings.Contains(rsc, `/radius add service=hotspot,ppp address="10.0.0.1" secret="`+orgSecret+`"`) ||
		!strings.Contains(rsc, "src-address="+peer) {
		t.Fatal("bootstrap script is not hub address, peer src-address, and org secret")
	}
	if !strings.Contains(rsc, "comment=syntropy-coa-source") ||
		!strings.Contains(rsc, `/radius add service=login address="10.0.0.1" secret="`+orgSecret+`" timeout=1s comment=syntropy-coa-source`) {
		t.Fatal("syntropy-coa-source missing")
	}
	if strings.Contains(rsc, "10.0.0.2") {
		t.Fatal("bootstrap script addresses the live peer")
	}
	if out.Radius.SecretOnce != orgSecret {
		t.Fatal("bootstrap response secret is not the org secret")
	}
	if !nasSecretIs(t, pool, platformNASName, platformSecretFixture) {
		t.Fatal("bootstrap changed the catch-all secret")
	}
	if !nasSecretIs(t, pool, peer, orgSecret) {
		t.Fatal("tier A nas row was not written with the org secret")
	}
}

func TestFrozenRouterEnrollDoesNotConsumeToken(t *testing.T) {
	pool := nasTestPool(t)
	ctx := context.Background()
	if liveBootstrapFrozenRouter != liveRouterID {
		t.Fatal("freeze id drifted from the live router")
	}
	routerID := uuid.MustParse(liveBootstrapFrozenRouter)
	orgID := uuid.New()
	if orgID.String() == liveOrgID {
		t.Fatal("fixture collided with the live organization")
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`DELETE FROM nas WHERE router_id = $1`, routerID)
	exec(`DELETE FROM routers WHERE id = $1 OR nas_identifier = 'syn-bbccb1b3ad5'`, routerID)
	exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Frozen fixture')`, orgID)
	siteID := uuid.New()
	exec(`INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Site')`, siteID, orgID)
	nasID := "syn-bbccb1b3ad5"
	exec(`INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, status)
		VALUES ($1, $2, $3, 'Live', $4, $5, 'online')`,
		routerID, orgID, siteID, "live"+routerID.String()[:8], nasID)

	plain := bytesRepeat(0x43, 32)
	master := bytesRepeat(0x0a, 32)
	provider, err := kms.NewLocalProvider(master, "test-key", 1)
	if err != nil {
		t.Fatal(err)
	}
	sealOrgRadius(t, pool, provider, orgID, plain)
	token := "frozen-enroll-" + orgID.String()
	exec(`INSERT INTO enrollment_tokens (router_id, token_hash, expires_at) VALUES ($1, $2, now() + interval '10 minutes')`,
		routerID, hashEnrollToken(token))
	exec(`INSERT INTO router_bootstrap_artifacts (
		org_id, router_id, path_token, mode, rsc_body, zero_touch_cmd, download_url, expires_at)
		VALUES ($1, $2, $3, 'full', 'stored-artifact-not-a-secret', ':', 'http://127.0.0.1/rsc', now() + interval '1 hour')`,
		orgID, routerID, "frozen-artifact-"+orgID.String())

	var livePeerBefore int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM nas WHERE nasname = '10.0.0.2'`).Scan(&livePeerBefore); err != nil {
		t.Fatal(err)
	}
	hubKey := base64.StdEncoding.EncodeToString(bytesRepeat(0x22, 32))
	s := NewService(pool, provider, nil, "127.0.0.1", "127.0.0.1:51820", hubKey, "portal.test", "http://127.0.0.1").
		WithRadiusSecret(platformSecretFixture)
	if _, err := s.IssueEnrollToken(ctx, orgID, routerID); !errors.Is(err, ErrBootstrapFrozen) {
		t.Fatalf("issue token: %v", err)
	}
	if _, err := s.Bootstrap(ctx, orgID, routerID, uuid.New(), auth.RoleOwner, BootstrapOptions{}); !errors.Is(err, ErrBootstrapFrozen) {
		t.Fatalf("bootstrap: %v", err)
	}
	resp, err := s.EnrollEdge(ctx, EnrollRequest{Token: token, UUID: nasID, PubKey: enrollPubKey(t)})
	if resp != "" || !errors.Is(err, ErrBootstrapFrozen) {
		t.Fatalf("enroll resp set=%v err=%v", resp != "", err)
	}

	var consumed, revoked bool
	if err := pool.QueryRow(ctx, `
		SELECT consumed_at IS NOT NULL, revoked_at IS NOT NULL
		FROM enrollment_tokens WHERE router_id = $1 AND token_hash = $2
	`, routerID, hashEnrollToken(token)).Scan(&consumed, &revoked); err != nil {
		t.Fatal(err)
	}
	if consumed || revoked {
		t.Fatal("frozen router token was consumed or revoked")
	}
	var extra int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM enrollment_tokens WHERE router_id = $1 AND token_hash <> $2`,
		routerID, hashEnrollToken(token)).Scan(&extra); err != nil || extra != 0 {
		t.Fatalf("minted %d tokens err=%v", extra, err)
	}
	var tier, livePeerAfter int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM nas WHERE router_id = $1`, routerID).Scan(&tier); err != nil || tier != 0 {
		t.Fatalf("freeze wrote %d nas rows err=%v", tier, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM nas WHERE nasname = '10.0.0.2'`).Scan(&livePeerAfter); err != nil || livePeerAfter != livePeerBefore {
		t.Fatalf("freeze changed the live peer nas rows %d -> %d err=%v", livePeerBefore, livePeerAfter, err)
	}
	body, _, err := s.FetchBootstrapRSC(ctx, "frozen-artifact-"+orgID.String())
	if err != nil || body != "stored-artifact-not-a-secret" {
		t.Fatalf("stored artifact not served: %v", err)
	}

	h := NewHandler(s)
	req := httptest.NewRequest(http.MethodPost, "/v1/edge/enroll", strings.NewReader(`{"token":"`+token+`","uuid":"`+nasID+`","pubkey":"ignored"}`))
	rec := httptest.NewRecorder()
	h.EdgeEnroll(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "BOOTSTRAP_FROZEN") {
		t.Fatalf("enroll handler status %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "radius_secret") || strings.Contains(rec.Body.String(), "tunnel_ip") {
		t.Fatal("handler built enrollResponseData")
	}
	if err := pool.QueryRow(ctx, `
		SELECT consumed_at IS NOT NULL FROM enrollment_tokens WHERE router_id = $1 AND token_hash = $2
	`, routerID, hashEnrollToken(token)).Scan(&consumed); err != nil || consumed {
		t.Fatal("handler consumed the frozen token")
	}

	bootReq := httptest.NewRequest(http.MethodPost, "/v1/routers/"+routerID.String()+"/bootstrap", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("routerId", routerID.String())
	bootReq = bootReq.WithContext(context.WithValue(
		middleware.WithPrincipal(bootReq.Context(), &auth.Claims{UserID: uuid.New(), OrgID: orgID, Role: auth.RoleOwner}),
		chi.RouteCtxKey, rctx))
	bootRec := httptest.NewRecorder()
	h.Bootstrap(bootRec, bootReq)
	if bootRec.Code != http.StatusConflict || !strings.Contains(bootRec.Body.String(), "BOOTSTRAP_FROZEN") {
		t.Fatalf("bootstrap handler status %d", bootRec.Code)
	}
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(bootRec.Body.Bytes(), &envelope); err != nil || envelope.Error.Code != "BOOTSTRAP_FROZEN" {
		t.Fatal("bootstrap handler code")
	}
}

func TestCoAPushSecretUsesOrgExceptFrozen(t *testing.T) {
	ctx := context.Background()
	pool := nasTestPool(t)
	orgID := uuid.New()
	if orgID.String() == liveOrgID {
		t.Fatal("refusing the live org")
	}
	plain := bytesRepeat(0x45, 32)
	master := bytesRepeat(0x0b, 32)
	provider, err := kms.NewLocalProvider(master, "test-key", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'CoA org')`, orgID); err != nil {
		t.Fatal(err)
	}
	sealOrgRadius(t, pool, provider, orgID, plain)
	bare := uuid.New()
	if bare == orgID || bare.String() == liveOrgID {
		t.Fatal("bare org collided with a reserved id")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'CoA bare')`, bare); err != nil {
		t.Fatal(err)
	}

	hubKey := base64.StdEncoding.EncodeToString(bytesRepeat(0x23, 32))
	s := NewService(pool, provider, nil, "127.0.0.1", "127.0.0.1:51820", hubKey, "portal.test", "http://127.0.0.1").
		WithRadiusSecret(platformSecretFixture)

	routerID := uuid.New()
	if bootstrapFrozen(routerID) || routerID.String() == liveRouterID {
		t.Fatal("fixture router is the frozen id")
	}
	orgSecret := orgRADIUSSecret(plain)
	if orgSecret == platformSecretFixture {
		t.Fatal("org secret fixture collided with the platform fixture")
	}
	got, ok := s.coaSecretForRouter(ctx, routerID, orgID)
	if !ok || got != orgSecret {
		t.Fatal("non-frozen router must select the org secret")
	}
	ops := CoASourceOps("10.0.0.1", got)
	if len(ops) == 0 {
		t.Fatal("coa source ops missing")
	}
	op := ops[len(ops)-1]
	if op.Params["address"] != "10.0.0.1" || op.Params["address"] == "10.0.0.2" {
		t.Fatal("coa source address is not the hub")
	}
	if op.Params["secret"] != orgSecret || op.Params["secret"] == platformSecretFixture {
		t.Fatal("coa source op is not the org secret")
	}

	frozen := uuid.MustParse(liveBootstrapFrozenRouter)
	got, ok = s.coaSecretForRouter(ctx, frozen, orgID)
	if !ok || got != platformSecretFixture {
		t.Fatal("frozen router must select the platform fixture")
	}

	if _, ok := s.coaSecretForRouter(ctx, routerID, bare); ok {
		t.Fatal("decrypt failure must skip a non-frozen router")
	}
	if _, ok := coaPushSecret(routerID, platformSecretFixture, orgSecret, false); ok {
		t.Fatal("a missing org secret must not fall back to the platform secret")
	}
}
