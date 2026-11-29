package platformadmin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/salanium/syntropy/services/api/internal/identity"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
)

func TestNewSetupTokenRoundTrip(t *testing.T) {
	raw, hash, err := newSetupToken()
	if err != nil || raw == "" || len(hash) != 32 {
		t.Fatalf("token: %v %q %d", err, raw, len(hash))
	}
	if string(hashSetupToken(raw)) != string(hash) {
		t.Fatal("hash mismatch")
	}
	if string(hashSetupToken(raw+"x")) == string(hash) {
		t.Fatal("different input must not match")
	}
	raw2, hash2, _ := newSetupToken()
	if raw == raw2 || string(hash) == string(hash2) {
		t.Fatal("tokens must be unique")
	}
}

// withFreshLimiter swaps in a per-test limiter so the package default's window
// cannot leak between tests.
func withFreshLimiter(t *testing.T) {
	t.Helper()
	old := setupLimit
	setupLimit = ratelimit.New(1000, time.Minute)
	t.Cleanup(func() { setupLimit = old })
}

func TestCompleteSetupHandler(t *testing.T) {
	withFreshLimiter(t)
	var calls int32
	var gotToken, gotPassword string
	h := &Handler{setup: func(_ context.Context, token, password string) error {
		atomic.AddInt32(&calls, 1)
		gotToken, gotPassword = token, password
		if token == "bad-token" {
			return ErrInvalidToken
		}
		if len(password) < MinPasswordLength {
			return ErrWeakPassword
		}
		return nil
	}}

	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/platform/admin/setup", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.CompleteSetup(rec, req)
		return rec
	}

	if rec := post(`{"token":"t","password":"short"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("weak password: status %d body %s", rec.Code, rec.Body.String())
	}
	if rec := post(`{"token":"bad-token","password":"long-enough-pass"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid token: status %d body %s", rec.Code, rec.Body.String())
	}
	if rec := post(`{"token":"good-token","password":"long-enough-pass"}`); rec.Code != http.StatusOK {
		t.Fatalf("valid setup: status %d body %s", rec.Code, rec.Body.String())
	}
	if gotToken != "good-token" || gotPassword != "long-enough-pass" {
		t.Fatalf("service got token=%q password=%q", gotToken, gotPassword)
	}
	if rec := post(`not-json`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json: status %d", rec.Code)
	}
	if calls != 3 {
		// weak password, invalid token, valid setup; malformed json never
		// reaches the service (decode rejects it first).
		t.Fatalf("service calls = %d, want 3", calls)
	}
}

func TestCompleteSetupProviderDown(t *testing.T) {
	withFreshLimiter(t)
	h := &Handler{setup: func(context.Context, string, string) error {
		return identity.ErrProviderUnavailable
	}}
	req := httptest.NewRequest(http.MethodPost, "/v1/platform/admin/setup", strings.NewReader(`{"token":"t","password":"long-enough-pass"}`))
	rec := httptest.NewRecorder()
	h.CompleteSetup(rec, req)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "AUTH_PROVIDER_UNAVAILABLE") {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestCompleteSetupServiceGuards(t *testing.T) {
	if err := CompleteSetup(context.Background(), nil, "", "long-enough-pass", nil); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("empty token: %v", err)
	}
	if err := CompleteSetup(context.Background(), nil, "tok", "short", nil); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("weak password: %v", err)
	}
}

func TestPlanInputValidation(t *testing.T) {
	s := &Service{}
	ctx := context.Background()
	actor := [16]byte{1}

	// Create with empty code
	_, err := s.CreatePlan(ctx, actor, CreatePlanInput{
		Code:       "",
		AmountKobo: i64(5000),
		MaxSites:   1,
		MaxRouters: 2,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty code: want ErrInvalidInput, got %v", err)
	}

	// Create with negative or zero amount
	_, err = s.CreatePlan(ctx, actor, CreatePlanInput{
		Code:       "starter",
		AmountKobo: i64(0),
		MaxSites:   1,
		MaxRouters: 2,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("zero amount: want ErrInvalidInput, got %v", err)
	}

	// Create with zero max sites
	_, err = s.CreatePlan(ctx, actor, CreatePlanInput{
		Code:       "starter",
		AmountKobo: i64(5000),
		MaxSites:   0,
		MaxRouters: 2,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("zero sites: want ErrInvalidInput, got %v", err)
	}

	// Create with zero max routers
	_, err = s.CreatePlan(ctx, actor, CreatePlanInput{
		Code:       "starter",
		AmountKobo: i64(5000),
		MaxSites:   1,
		MaxRouters: 0,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("zero routers: want ErrInvalidInput, got %v", err)
	}
}

func i64(v int64) *int64 { return &v }
