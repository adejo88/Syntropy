package portal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/fleet"
	"github.com/salanium/syntropy/services/api/internal/packages"
)

type fakeRouters struct {
	rt  fleet.Router
	err error
}

func (f fakeRouters) ResolveRouterBySlug(_ context.Context, _ string) (fleet.Router, string, error) {
	return f.rt, "Main Gate", f.err
}

type fakePkgs struct {
	items []packages.Package
	err   error
}

func (f fakePkgs) ListActiveForOrg(_ context.Context, _, _ uuid.UUID) ([]packages.Package, error) {
	return f.items, f.err
}

type fakeSessions struct {
	cands         []CaptiveSession
	ipCands       []CaptiveSession
	detailedMac   *DetailedSession
	detailedIP    *DetailedSession
	detailedToken *DetailedSession
	detailedCode  *DetailedSession
	codeGrants    []DetailedSession
	err           error
	gotMac        string
	gotIP         string
	gotToken      string
	gotCode       string
	called        int
	ipCalled      int
	tokenCalled   int
	codeCalled    int
}

func (f *fakeSessions) ByMAC(_ context.Context, _, _ uuid.UUID, mac string) ([]CaptiveSession, error) {
	f.called++
	f.gotMac = mac
	return f.cands, f.err
}

func (f *fakeSessions) ByIP(_ context.Context, _, _ uuid.UUID, ip string) ([]CaptiveSession, error) {
	f.ipCalled++
	f.gotIP = ip
	return f.ipCands, f.err
}

func (f *fakeSessions) DetailedByMAC(_ context.Context, _, _ uuid.UUID, mac string) (*DetailedSession, error) {
	f.called++
	f.gotMac = mac
	return f.detailedMac, f.err
}

func (f *fakeSessions) DetailedByIP(_ context.Context, _, _ uuid.UUID, ip string) (*DetailedSession, error) {
	f.ipCalled++
	f.gotIP = ip
	return f.detailedIP, f.err
}

func (f *fakeSessions) DetailedByToken(_ context.Context, _, _ uuid.UUID, token string) (*DetailedSession, error) {
	f.tokenCalled++
	f.gotToken = token
	return f.detailedToken, f.err
}

func (f *fakeSessions) DetailedByCode(_ context.Context, _, _ uuid.UUID, code string) (*DetailedSession, error) {
	f.codeCalled++
	f.gotCode = code
	return f.detailedCode, f.err
}

func (f *fakeSessions) DetailedGrantsByCode(_ context.Context, _, _ uuid.UUID, code string) ([]DetailedSession, error) {
	f.codeCalled++
	f.gotCode = code
	if f.codeGrants != nil {
		return f.codeGrants, f.err
	}
	if f.detailedCode != nil {
		return []DetailedSession{*f.detailedCode}, f.err
	}
	return nil, f.err
}

func testRouter() fleet.Router {
	slug := "lab-gate"
	loginBase := "http://10.10.0.1/login"
	return fleet.Router{
		ID:                  uuid.MustParse("550e8400-e29b-41d4-a716-446655440030"),
		OrgID:               uuid.MustParse("550e8400-e29b-41d4-a716-446655440010"),
		SiteID:              uuid.MustParse("550e8400-e29b-41d4-a716-446655440020"),
		Name:                "Gate AP",
		PortalSlug:          slug,
		HotspotLoginBaseURL: &loginBase,
	}
}

func newCaptiveTestMux(h *CaptiveHandler) *chi.Mux {
	mux := chi.NewRouter()
	mux.Get("/v1/captive/{routerSlug}", h.State)
	mux.Get("/v1/captive/{routerSlug}/stats", h.SessionStats)
	mux.Get("/v1/portal/{routerSlug}/session/stats", h.SessionStats)
	return mux
}

func doCaptive(mux *chi.Mux, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// decodeBody parses the JSON body into a generic map for field assertions.
func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body not json: %v (%q)", err, rec.Body.String())
	}
	return body
}

func TestCaptiveStateUnknownSlug(t *testing.T) {
	h := NewCaptiveHandler(fakeRouters{err: fleet.ErrNotFound}, fakePkgs{}, nil, "https://gate.example")
	rec := doCaptive(newCaptiveTestMux(h), "/v1/captive/nope")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["error"].(map[string]any)["code"] != "PORTAL_NOT_FOUND" {
		t.Fatalf("error code = %v", body["error"])
	}
}

func TestCaptiveStateNoMacIsCaptiveProbeAnswer(t *testing.T) {
	pkgs := fakePkgs{items: []packages.Package{{ID: uuid.New(), Name: "1 Hour"}}}
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, pkgs, nil, "https://gate.example")
	rec := doCaptive(newCaptiveTestMux(h), "/v1/captive/lab-gate")

	if ct := rec.Header().Get("Content-Type"); ct != CaptiveMediaType+"; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q", cc)
	}
	if etag := rec.Header().Get("ETag"); etag == "" || !strings.HasPrefix(etag, `"`) {
		t.Fatalf("ETag missing or unquoted: %q", etag)
	}
	body := decodeBody(t, rec)
	if body["captive"] != true {
		t.Fatalf("captive = %v, want true", body["captive"])
	}
	if body["user-portal-url"] != "https://gate.example/p/lab-gate" {
		t.Fatalf("user-portal-url = %v", body["user-portal-url"])
	}
	if body["can-extend-session"] != true {
		t.Fatalf("can-extend-session = %v, want true when org sells packages", body["can-extend-session"])
	}
	for _, absent := range []string{"seconds-remaining", "bytes-remaining"} {
		if _, ok := body[absent]; ok {
			t.Fatalf("%s must be omitted on captive answers", absent)
		}
	}
}

func TestCaptiveStateUnknownMacStillCaptive(t *testing.T) {
	sess := &fakeSessions{} // no candidates
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
	rec := doCaptive(newCaptiveTestMux(h), "/v1/captive/lab-gate?mac=AA-BB-CC-DD-EE-FF")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["captive"] != true {
		t.Fatalf("captive = %v, want true for unknown MAC", body["captive"])
	}
	if _, ok := body["seconds-remaining"]; ok {
		t.Fatal("seconds-remaining must be omitted for unknown MAC")
	}
	if sess.gotMac != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("MAC not normalized before store lookup: %q", sess.gotMac)
	}
}

func TestCaptiveStateActiveSessionFullBody(t *testing.T) {
	now := time.Now().UTC()
	limit := int64(2 * 1024 * 1024 * 1024) // 2 GiB
	used := int64(1073741824)              // 1 GiB used
	sess := &fakeSessions{cands: []CaptiveSession{{
		EntitlementID: uuid.MustParse("550e8400-e29b-41d4-a716-446655440060"),
		Status:        "active",
		ExpiresAt:     now.Add(time.Hour),
		BytesUsed:     used,
		BytesLimit:    &limit,
	}}}
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
	rec := doCaptive(newCaptiveTestMux(h), "/v1/captive/lab-gate?mac=AA%3ABB%3ACC%3ADD%3AEE%3AFF")
	body := decodeBody(t, rec)

	if body["captive"] != false {
		t.Fatalf("captive = %v, want false", body["captive"])
	}
	if body["can-extend-session"] != true {
		t.Fatalf("can-extend-session = %v, want true online", body["can-extend-session"])
	}
	secs, ok := body["seconds-remaining"].(float64)
	if !ok || secs < 3595 || secs > 3600 {
		t.Fatalf("seconds-remaining = %v, want ~3600", body["seconds-remaining"])
	}
	if got := body["bytes-remaining"].(float64); got != float64(limit-used) {
		t.Fatalf("bytes-remaining = %v, want %d", body["bytes-remaining"], limit-used)
	}
	if body["user-portal-url"] != "https://gate.example/p/lab-gate" {
		t.Fatalf("user-portal-url = %v", body["user-portal-url"])
	}
}

func TestCaptiveStateUnlimitedQuotaOmitsBytesRemaining(t *testing.T) {
	now := time.Now().UTC()
	sess := &fakeSessions{cands: []CaptiveSession{{
		Status:     "active",
		ExpiresAt:  now.Add(30 * time.Minute),
		BytesUsed:  500,
		BytesLimit: nil,
	}}}
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "")
	rec := doCaptive(newCaptiveTestMux(h), "/v1/captive/lab-gate?mac=aabbccddeeff")
	body := decodeBody(t, rec)
	if body["captive"] != false {
		t.Fatalf("captive = %v", body["captive"])
	}
	if _, ok := body["bytes-remaining"]; ok {
		t.Fatal("bytes-remaining must be omitted when bytes_limit IS NULL")
	}
	if secs, ok := body["seconds-remaining"].(float64); !ok || secs <= 0 {
		t.Fatalf("seconds-remaining = %v", body["seconds-remaining"])
	}
}

func TestCaptiveStateExpiredOrExhaustedFallsBackToCaptive(t *testing.T) {
	now := time.Now().UTC()
	limit := int64(1024)
	exhausted := int64(1024) // used >= limit
	cases := map[string]CaptiveSession{
		"expired":         {Status: "active", ExpiresAt: now.Add(-time.Minute)},
		"revoked":         {Status: "revoked", ExpiresAt: now.Add(time.Hour)},
		"pending":         {Status: "pending_fulfillment", ExpiresAt: now.Add(time.Hour)},
		"quota_exhausted": {Status: "active", ExpiresAt: now.Add(time.Hour), BytesUsed: exhausted, BytesLimit: &limit},
	}
	for name, cs := range cases {
		t.Run(name, func(t *testing.T) {
			sess := &fakeSessions{cands: []CaptiveSession{cs}}
			h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
			rec := doCaptive(newCaptiveTestMux(h), "/v1/captive/lab-gate?mac=aa:bb:cc:dd:ee:ff")
			body := decodeBody(t, rec)
			if body["captive"] != true {
				t.Fatalf("captive = %v, want true for %s", body["captive"], name)
			}
			for _, absent := range []string{"seconds-remaining", "bytes-remaining"} {
				if _, ok := body[absent]; ok {
					t.Fatalf("%s must be omitted for %s", absent, name)
				}
			}
		})
	}
}

func TestCaptiveStateETagRevalidation(t *testing.T) {
	now := time.Now().UTC()
	limit := int64(4096)
	sess := &fakeSessions{cands: []CaptiveSession{{
		Status: "grace", ExpiresAt: now.Add(10 * time.Minute), BytesUsed: 100, BytesLimit: &limit,
	}}}
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
	mux := newCaptiveTestMux(h)

	first := doCaptive(mux, "/v1/captive/lab-gate?mac=aa:bb:cc:dd:ee:ff")
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("first response must carry ETag")
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/captive/lab-gate?mac=aa:bb:cc:dd:ee:ff", nil)
	req.Header.Set("If-None-Match", etag)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match status = %d, want 304", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("304 must have empty body, got %q", rec.Body.String())
	}
	if rec.Header().Get("ETag") != etag {
		t.Fatal("304 must echo ETag")
	}

	// Weak comparison (W/ prefix) must also match.
	req2 := httptest.NewRequest(http.MethodGet, "/v1/captive/lab-gate?mac=aa:bb:cc:dd:ee:ff", nil)
	req2.Header.Set("If-None-Match", "W/"+etag)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNotModified {
		t.Fatalf("weak If-None-Match status = %d, want 304", rec2.Code)
	}

	// Mismatched validator → full 200.
	req3 := httptest.NewRequest(http.MethodGet, "/v1/captive/lab-gate?mac=aa:bb:cc:dd:ee:ff", nil)
	req3.Header.Set("If-None-Match", `"stale"`)
	rec3 := httptest.NewRecorder()
	mux.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("mismatched If-None-Match status = %d, want 200", rec3.Code)
	}
}

func TestCaptiveStateMalformedMacRejectedWithoutEcho(t *testing.T) {
	sess := &fakeSessions{}
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
	for _, raw := range []string{"not-a-mac", "AA:BB:CC:DD:EE", "zz:bb:cc:dd:ee:ff", "AA:BB:C:DD:EE:FF", "%00"} {
		rec := doCaptive(newCaptiveTestMux(h), "/v1/captive/lab-gate?mac="+raw)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("mac=%q status = %d, want 400", raw, rec.Code)
		}
		if strings.Contains(rec.Body.String(), raw) {
			t.Fatalf("raw mac %q must never be echoed back", raw)
		}
		if sess.called != 0 {
			t.Fatal("store must not be consulted for malformed mac")
		}
	}
}

func TestNormalizeMACAcceptsRouterOSAndColonForms(t *testing.T) {
	cases := map[string]string{
		"AA-BB-CC-DD-EE-FF":   "aa:bb:cc:dd:ee:ff",
		"aa:bb:cc:dd:ee:ff":   "aa:bb:cc:dd:ee:ff",
		"aabbccddeeff":        "aa:bb:cc:dd:ee:ff",
		" AA:BB:CC-DD-EE-FF ": "aa:bb:cc:dd:ee:ff",
	}
	for in, want := range cases {
		got, err := normalizeMAC(in)
		if err != nil || got != want {
			t.Errorf("normalizeMAC(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "11:22:33:44:55", "11:22:33:44:55:66:77", "gg:22:33:44:55:66", "11223344556"} {
		if _, err := normalizeMAC(bad); err == nil {
			t.Errorf("normalizeMAC(%q) should fail", bad)
		}
	}
}

func TestCaptiveStateRateLimited(t *testing.T) {
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, nil, "https://gate.example")
	mux := newCaptiveTestMux(h)
	target := "http://10.9.9.9/v1/captive/lab-gate"
	var last int
	for i := 0; i < 65; i++ {
		last = doCaptive(mux, target).Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("after 61+ requests status = %d, want 429", last)
	}
}

func TestCaptiveStateStoreErrorIs500(t *testing.T) {
	sess := &fakeSessions{err: errors.New("db down")}
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
	rec := doCaptive(newCaptiveTestMux(h), "/v1/captive/lab-gate?mac=aa:bb:cc:dd:ee:ff")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestCaptiveUserPortalURLFallbackFromLoginBaseURL(t *testing.T) {
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, nil, "")
	rt := testRouter()
	if got := h.userPortalURL(rt); got != "http://10.10.0.1/p/lab-gate" {
		t.Fatalf("fallback user-portal-url = %q", got)
	}
}

func TestCaptiveStateIPFallbackWhenMACAbsent(t *testing.T) {
	now := time.Now().UTC()
	sess := &fakeSessions{ipCands: []CaptiveSession{{
		Status:    "active",
		ExpiresAt: now.Add(time.Hour),
		BytesUsed: 0,
	}}}
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
	mux := newCaptiveTestMux(h)
	// Request WITHOUT ?mac= — should fall back to IP-based lookup.
	rec := doCaptive(mux, "/v1/captive/lab-gate")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["captive"] != false {
		t.Fatalf("captive = %v, want false via IP fallback", body["captive"])
	}
	if sess.called != 0 {
		t.Fatal("ByMAC must not be called when mac is absent")
	}
	if sess.ipCalled != 1 {
		t.Fatalf("ByIP called %d times, want 1", sess.ipCalled)
	}
}

func TestSessionStatsConnectedByMAC(t *testing.T) {
	now := time.Now().UTC()
	limit := int64(2 * 1024 * 1024 * 1024) // 2GB
	inOct := int64(10485760)               // 10MB
	outOct := int64(52428800)              // 50MB
	sessTime := int64(1800)
	fupRate := "512k/512k"
	fupThresh := int64(1073741824)

	sess := &fakeSessions{
		detailedMac: &DetailedSession{
			EntitlementID:  uuid.MustParse("550e8400-e29b-41d4-a716-446655440050"),
			Status:         "active",
			Source:         "payment",
			ServiceType:    "hotspot",
			PlanName:       "Daily 2GB Plan",
			RateLimit:      "5M/10M",
			StartsAt:       now.Add(-30 * time.Minute),
			ExpiresAt:      now.Add(30 * time.Minute),
			DurationSec:    3600,
			BytesUsed:      500000000,
			BytesLimit:     &limit,
			FupRateLimit:   &fupRate,
			FupThreshold:   &fupThresh,
			SharedUsers:    1,
			MacAddress:     "aa:bb:cc:dd:ee:ff",
			FramedIP:       "10.10.0.42",
			RadiusUsername: "e_550e8400",
			NasIdentifier:  "nas-01",
			RouterName:     "Gate AP",
			SiteName:       "Main Gate",
			SessionTimeSec: &sessTime,
			InputOctets:    &inOct,
			OutputOctets:   &outOct,
			Online:         true,
		},
	}

	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
	mux := newCaptiveTestMux(h)
	rec := doCaptive(mux, "/v1/portal/lab-gate/session/stats?mac=aa:bb:cc:dd:ee:ff")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var resp SessionStatsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("json decode error: %v", err)
	}

	if !resp.Connected {
		t.Fatal("expected connected to be true")
	}
	if resp.PlanName != "Daily 2GB Plan" {
		t.Fatalf("plan_name = %q, want 'Daily 2GB Plan'", resp.PlanName)
	}
	if resp.RateLimit != "5M/10M" {
		t.Fatalf("rate_limit = %q, want '5M/10M'", resp.RateLimit)
	}
	if resp.MacAddress != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("mac_address = %q", resp.MacAddress)
	}
	if resp.RadiusUsername != "e_550e8400" {
		t.Fatalf("radius_username = %q", resp.RadiusUsername)
	}
	if resp.SecondsRemaining == nil || *resp.SecondsRemaining <= 0 {
		t.Fatalf("seconds_remaining invalid: %v", resp.SecondsRemaining)
	}
	if resp.BytesRemaining == nil || *resp.BytesRemaining != (limit-500000000) {
		t.Fatalf("bytes_remaining = %v, want %d", resp.BytesRemaining, limit-500000000)
	}
	if resp.TotalOctets != (inOct + outOct) {
		t.Fatalf("total_octets = %d, want %d", resp.TotalOctets, inOct+outOct)
	}
	if !resp.Online {
		t.Fatal("expected online to be true")
	}
}

func TestSessionStatsConnectedByToken(t *testing.T) {
	now := time.Now().UTC()
	sess := &fakeSessions{
		detailedToken: &DetailedSession{
			EntitlementID:  uuid.MustParse("550e8400-e29b-41d4-a716-446655440050"),
			Status:         "active",
			Source:         "voucher",
			ServiceType:    "hotspot",
			PlanName:       "Weekly Pass",
			RateLimit:      "10M/20M",
			StartsAt:       now.Add(-time.Hour),
			ExpiresAt:      now.Add(24 * time.Hour),
			BytesUsed:      1000000,
			RadiusUsername: "e_weekly",
			Online:         false,
		},
	}

	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
	mux := newCaptiveTestMux(h)
	rec := doCaptive(mux, "/v1/portal/lab-gate/session/stats?token=secret-restore-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var resp SessionStatsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("json decode: %v", err)
	}

	if !resp.Connected {
		t.Fatal("expected connected to be true via token")
	}
	if resp.PlanName != "Weekly Pass" {
		t.Fatalf("plan_name = %q", resp.PlanName)
	}
	if sess.tokenCalled != 1 {
		t.Fatalf("tokenCalled = %d, want 1", sess.tokenCalled)
	}
}

func TestSessionStatsNotConnected(t *testing.T) {
	sess := &fakeSessions{}
	pkgs := fakePkgs{items: []packages.Package{{ID: uuid.New(), Name: "Daily Plan"}}}
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, pkgs, sess, "https://gate.example")
	mux := newCaptiveTestMux(h)
	rec := doCaptive(mux, "/v1/portal/lab-gate/session/stats?mac=aa:bb:cc:dd:ee:ff")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var resp SessionStatsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("json decode: %v", err)
	}

	if resp.Connected {
		t.Fatal("expected connected to be false")
	}
	if !resp.CanExtendSession {
		t.Fatal("expected can_extend_session to be true")
	}
}

func TestSessionStatsExpiredSessionReturnsDisconnected(t *testing.T) {
	now := time.Now().UTC()
	sess := &fakeSessions{
		detailedMac: &DetailedSession{
			EntitlementID: uuid.MustParse("550e8400-e29b-41d4-a716-446655440050"),
			Status:        "active",
			ExpiresAt:     now.Add(-10 * time.Minute), // expired!
			BytesUsed:     100,
		},
	}
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
	mux := newCaptiveTestMux(h)
	rec := doCaptive(mux, "/v1/portal/lab-gate/session/stats?mac=aa:bb:cc:dd:ee:ff")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	var resp SessionStatsResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Connected {
		t.Fatal("expired session must return connected = false")
	}
}

func TestSessionStatsConnectedByCode(t *testing.T) {
	now := time.Now().UTC()
	sess := &fakeSessions{
		detailedCode: &DetailedSession{
			EntitlementID:  uuid.MustParse("550e8400-e29b-41d4-a716-446655440050"),
			Status:         "active",
			Source:         "voucher",
			ServiceType:    "hotspot",
			PlanName:       "Daily 2GB Plan",
			RateLimit:      "5M/10M",
			StartsAt:       now.Add(-time.Hour),
			ExpiresAt:      now.Add(12 * time.Hour),
			BytesUsed:      500000000,
			RadiusUsername: "e_voucher1",
			Online:         true,
		},
	}

	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
	mux := newCaptiveTestMux(h)
	rec := doCaptive(mux, "/v1/portal/lab-gate/session/stats?code=ABC12-XYZ34")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var resp SessionStatsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("json decode error: %v", err)
	}

	if !resp.Connected {
		t.Fatal("expected connected to be true via code")
	}
	if resp.PlanName != "Daily 2GB Plan" {
		t.Fatalf("plan_name = %q, want 'Daily 2GB Plan'", resp.PlanName)
	}
	if sess.codeCalled != 1 {
		t.Fatalf("codeCalled = %d, want 1", sess.codeCalled)
	}
	if sess.gotCode != "ABC12-XYZ34" {
		t.Fatalf("gotCode = %q, want ABC12-XYZ34", sess.gotCode)
	}
}

func TestSessionStatsConnectedByIP(t *testing.T) {
	now := time.Now().UTC()
	sess := &fakeSessions{
		detailedIP: &DetailedSession{
			EntitlementID:  uuid.MustParse("550e8400-e29b-41d4-a716-446655440050"),
			Status:         "active",
			Source:         "voucher",
			ServiceType:    "hotspot",
			PlanName:       "Daily 2GB Plan",
			RateLimit:      "5M/10M",
			StartsAt:       now.Add(-time.Hour),
			ExpiresAt:      now.Add(12 * time.Hour),
			BytesUsed:      500000000,
			RadiusUsername: "e_ip1",
			Online:         true,
		},
	}

	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
	mux := newCaptiveTestMux(h)
	rec := doCaptive(mux, "/v1/portal/lab-gate/session/stats?ip=192.168.88.200")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var resp SessionStatsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("json decode error: %v", err)
	}

	if !resp.Connected {
		t.Fatal("expected connected to be true via IP")
	}
	if sess.ipCalled != 1 {
		t.Fatalf("ipCalled = %d, want 1", sess.ipCalled)
	}
	if sess.gotIP != "192.168.88.200" {
		t.Fatalf("gotIP = %q, want 192.168.88.200", sess.gotIP)
	}
}

func TestSessionStatsReturnsAllSharedVoucherGrants(t *testing.T) {
	now := time.Now().UTC()
	sess := &fakeSessions{codeGrants: []DetailedSession{
		{
			EntitlementID: uuid.New(), Status: "active", Source: "voucher",
			PlanName: "Current grant", ExpiresAt: now.Add(time.Hour),
			BytesUsed: 25, NetworkState: "plan_active", UsageFreshness: "final",
		},
		{
			EntitlementID: uuid.New(), Status: "expired", Source: "voucher",
			PlanName: "Earlier grant", ExpiresAt: now.Add(-time.Hour),
			BytesUsed: 50, NetworkState: "plan_active", UsageFreshness: "final",
		},
	}}
	h := NewCaptiveHandler(fakeRouters{rt: testRouter()}, fakePkgs{}, sess, "https://gate.example")
	rec := doCaptive(newCaptiveTestMux(h), "/v1/portal/lab-gate/session/stats?code=SHARED-TEST")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["connected"] != true || body["usage_freshness"] != "final" {
		t.Fatalf("current grant was not selected: %v", body)
	}
	grants, ok := body["grants"].([]any)
	if !ok || len(grants) != 2 {
		t.Fatalf("shared voucher grants = %v", body["grants"])
	}
	earlier := grants[1].(map[string]any)
	if earlier["plan_name"] != "Earlier grant" || earlier["status"] != "expired" {
		t.Fatalf("earlier grant was hidden: %v", earlier)
	}
}
