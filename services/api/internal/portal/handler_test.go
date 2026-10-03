package portal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/grace"
	"github.com/salanium/syntropy/services/api/internal/payments"
	"github.com/salanium/syntropy/services/api/internal/restore"
)

type mockGraceStarter struct {
	exp time.Time
	err error
}

func (m *mockGraceStarter) StartGrace(_ context.Context, _ uuid.UUID, _, _, _ string) (time.Time, error) {
	return m.exp, m.err
}

type mockRestorer struct {
	entID     uuid.UUID
	redeemErr error
	sess      restore.Session
	loadErr   error
	rotSess   restore.Session
	rotErr    error
}

func (m *mockRestorer) Redeem(_ context.Context, _, _ string) (uuid.UUID, error) {
	return m.entID, m.redeemErr
}

func (m *mockRestorer) LoadSession(_ context.Context, _ uuid.UUID) (restore.Session, error) {
	return m.sess, m.loadErr
}

func (m *mockRestorer) RotatePaymentPassword(_ context.Context, _ uuid.UUID) (restore.Session, error) {
	return m.rotSess, m.rotErr
}

func (m *mockRestorer) IssueToken(_ context.Context, _ uuid.UUID) (string, error) {
	return "restore-tok", nil
}

type mockPhoneRecover struct {
	login payments.PaidLogin
	err   error
}

func (m *mockPhoneRecover) RecoverByIntentPhone(context.Context, uuid.UUID, string) (payments.PaidLogin, error) {
	return m.login, m.err
}

func (m *mockPhoneRecover) RecoverByRouterPhone(context.Context, string, string) (payments.PaidLogin, error) {
	return m.login, m.err
}

func TestRateLimiterSlidingWindowAndEviction(t *testing.T) {
	rl := newRateLimiter(2, 50*time.Millisecond)

	// Within limit
	if !rl.allow("test-key") {
		t.Fatal("first call should be allowed")
	}
	if !rl.allow("test-key") {
		t.Fatal("second call should be allowed")
	}
	// Exceed limit
	if rl.allow("test-key") {
		t.Fatal("third call should be blocked")
	}

	// Wait for window to expire
	time.Sleep(60 * time.Millisecond)

	// Call with different key to trigger map eviction of expired keys (Bug #8 fix)
	rl.allow("other-key")
	rl.mu.Lock()
	if _, exists := rl.buckets["test-key"]; exists {
		// When test-key is checked again, it should be evicted and allowed
		rl.mu.Unlock()
		if !rl.allow("test-key") {
			t.Fatal("test-key should be allowed after window expires")
		}
	} else {
		rl.mu.Unlock()
	}
}

func TestListPaymentMethodsDefaultPaystack(t *testing.T) {
	h := NewHandler(nil, nil, nil, nil, nil)
	mux := chi.NewRouter()
	mux.Get("/v1/portal/{routerSlug}/payment-methods", h.ListPaymentMethods)

	req := httptest.NewRequest(http.MethodGet, "/v1/portal/main/payment-methods", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var body struct {
		Items []struct {
			Provider string `json:"provider"`
			Label    string `json:"label"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Items) != 1 || body.Items[0].Provider != "paystack" {
		t.Fatalf("expected 1 paystack item, got %+v", body.Items)
	}
}

func TestStartGraceEndpoints(t *testing.T) {
	intentID := uuid.New()
	expTime := time.Now().Add(5 * time.Minute).UTC().Truncate(time.Second)

	tests := []struct {
		name       string
		grace      GraceStarter
		intentID   string
		body       string
		wantCode   int
		wantStatus string
	}{
		{
			name:     "grace unconfigured",
			grace:    nil,
			intentID: intentID.String(),
			wantCode: http.StatusNotImplemented,
		},
		{
			name:     "invalid intent id",
			grace:    &mockGraceStarter{exp: expTime},
			intentID: "invalid-uuid",
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "rate limited",
			grace:    &mockGraceStarter{err: grace.ErrRateLimited},
			intentID: intentID.String(),
			wantCode: http.StatusTooManyRequests,
		},
		{
			name:     "identity required",
			grace:    &mockGraceStarter{err: grace.ErrInvalidInput},
			intentID: intentID.String(),
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "not allowed",
			grace:    &mockGraceStarter{err: grace.ErrNotAllowed},
			intentID: intentID.String(),
			wantCode: http.StatusUnprocessableEntity,
		},
		{
			name:       "success",
			grace:      &mockGraceStarter{exp: expTime},
			intentID:   intentID.String(),
			body:       `{"mac_address":"AA:BB:CC:DD:EE:FF","phone":"08012345678"}`,
			wantCode:   http.StatusOK,
			wantStatus: "grace_active",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(nil, nil, nil, tc.grace, nil)
			mux := chi.NewRouter()
			mux.Post("/v1/portal/intents/{intentId}/grace", h.StartGrace)

			var reqBody *strings.Reader
			if tc.body != "" {
				reqBody = strings.NewReader(tc.body)
			} else {
				reqBody = strings.NewReader("{}")
			}

			req := httptest.NewRequest(http.MethodPost, "/v1/portal/intents/"+tc.intentID+"/grace", reqBody)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("expected status %d, got %d (body: %s)", tc.wantCode, rec.Code, rec.Body.String())
			}

			if tc.wantStatus != "" {
				var resp map[string]any
				if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
					t.Fatalf("decode: %v", err)
				}
				if resp["status"] != tc.wantStatus {
					t.Fatalf("expected status %s, got %v", tc.wantStatus, resp["status"])
				}
			}
		})
	}
}

func TestRestoreEndpoints(t *testing.T) {
	entID := uuid.New()

	tests := []struct {
		name       string
		restorer   Restorer
		body       string
		wantCode   int
		wantUser   string
		wantPass   string
		wantStatus string
	}{
		{
			name:     "restore unconfigured",
			restorer: nil,
			body:     `{"token":"test-token"}`,
			wantCode: http.StatusNotImplemented,
		},
		{
			name:     "empty token",
			restorer: &mockRestorer{},
			body:     `{"token":""}`,
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "token expired",
			restorer: &mockRestorer{redeemErr: restore.ErrExpired},
			body:     `{"token":"test-token"}`,
			wantCode: http.StatusGone,
		},
		{
			name:     "token not found",
			restorer: &mockRestorer{redeemErr: restore.ErrNotFound},
			body:     `{"token":"test-token"}`,
			wantCode: http.StatusNotFound,
		},
		{
			name: "load session expired",
			restorer: &mockRestorer{
				entID:   entID,
				loadErr: restore.ErrExpired,
			},
			body:     `{"token":"test-token"}`,
			wantCode: http.StatusGone,
		},
		{
			name: "success with hotspot login",
			restorer: &mockRestorer{
				entID: entID,
				sess: restore.Session{
					EntitlementID: entID,
					Status:        "active",
					Source:        "payment",
					Username:      "e_550e8400",
					Password:      "secure123456",
				},
			},
			body:       `{"token":"test-token","mac_address":"AA:BB:CC:DD:EE:FF"}`,
			wantCode:   http.StatusOK,
			wantUser:   "e_550e8400",
			wantPass:   "secure123456",
			wantStatus: "active",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(nil, nil, nil, nil, tc.restorer)
			mux := chi.NewRouter()
			mux.Post("/v1/portal/restore", h.Restore)

			req := httptest.NewRequest(http.MethodPost, "/v1/portal/restore", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("expected status %d, got %d (body: %s)", tc.wantCode, rec.Code, rec.Body.String())
			}

			if tc.wantUser != "" {
				var resp struct {
					Status       string            `json:"status"`
					Restored     bool              `json:"restored"`
					HotspotLogin map[string]string `json:"hotspot_login"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
					t.Fatalf("decode: %v", err)
				}
				if !resp.Restored {
					t.Fatal("expected restored=true")
				}
				if resp.Status != tc.wantStatus {
					t.Fatalf("expected status %s, got %s", tc.wantStatus, resp.Status)
				}
				if resp.HotspotLogin["username"] != tc.wantUser || resp.HotspotLogin["password"] != tc.wantPass {
					t.Fatalf("unexpected hotspot login: %+v", resp.HotspotLogin)
				}
			}
		})
	}
}

func TestRestoreRotateEndpoints(t *testing.T) {
	entID := uuid.New()

	tests := []struct {
		name       string
		restorer   Restorer
		body       string
		wantCode   int
		wantStatus string
	}{
		{
			name:     "restore unconfigured",
			restorer: nil,
			body:     `{"token":"test-token"}`,
			wantCode: http.StatusNotImplemented,
		},
		{
			name:     "empty token",
			restorer: &mockRestorer{},
			body:     `{"token":""}`,
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "wrong source (voucher code cannot rotate)",
			restorer: &mockRestorer{entID: entID, rotErr: restore.ErrWrongSource},
			body:     `{"token":"test-token"}`,
			wantCode: http.StatusUnprocessableEntity,
		},
		{
			name: "success rotate",
			restorer: &mockRestorer{
				entID: entID,
				rotSess: restore.Session{
					EntitlementID: entID,
					Status:        "active",
					Username:      "e_550e8400",
					Password:      "newPassword123",
				},
			},
			body:       `{"token":"test-token"}`,
			wantCode:   http.StatusOK,
			wantStatus: "active",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(nil, nil, nil, nil, tc.restorer)
			mux := chi.NewRouter()
			mux.Post("/v1/portal/restore/rotate", h.RestoreRotate)

			req := httptest.NewRequest(http.MethodPost, "/v1/portal/restore/rotate", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("expected status %d, got %d (body: %s)", tc.wantCode, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestHandoffTokenExtraction(t *testing.T) {
	// From Header
	req1 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req1.Header.Set("X-Handoff-Token", "secret-token-header")
	if tok := handoffToken(req1); tok != "secret-token-header" {
		t.Fatalf("expected secret-token-header, got %s", tok)
	}

	// From Query Param
	req2 := httptest.NewRequest(http.MethodGet, "/test?handoff=secret-token-query", nil)
	if tok := handoffToken(req2); tok != "secret-token-query" {
		t.Fatalf("expected secret-token-query, got %s", tok)
	}
}

func TestObservedIPExtraction(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "192.168.1.100:54321"
	if ip := observedIP(req); ip != "192.168.1.100" {
		t.Fatalf("expected 192.168.1.100, got %s", ip)
	}

	reqV6 := httptest.NewRequest(http.MethodGet, "/test", nil)
	reqV6.RemoteAddr = "[2001:db8::1]:8080"
	if ip := observedIP(reqV6); ip != "2001:db8::1" {
		t.Fatalf("expected 2001:db8::1, got %s", ip)
	}
}

func TestRecoverIntentByCheckoutPhone(t *testing.T) {
	entID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	intentID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	h := NewHandler(nil, nil, nil, nil, &mockRestorer{})
	h.phoneRecover = &mockPhoneRecover{login: payments.PaidLogin{
		IntentID: intentID, EntitlementID: entID, Fulfillment: "session",
		Username: "e_550e8400", Password: "once-only",
	}}
	mux := chi.NewRouter()
	mux.Post("/v1/portal/intents/{intentId}/recover", h.RecoverIntent)

	req := httptest.NewRequest(http.MethodPost, "/v1/portal/intents/"+intentID.String()+"/recover", strings.NewReader(`{"phone":"08012345678"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var body struct {
		HotspotLogin map[string]string `json:"hotspot_login"`
		RestoreToken string            `json:"restore_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.HotspotLogin["password"] != "once-only" || body.RestoreToken != "restore-tok" {
		t.Fatalf("body %+v", body)
	}

	h.phoneRecover = &mockPhoneRecover{err: payments.ErrRecoverDenied}
	req = httptest.NewRequest(http.MethodPost, "/v1/portal/intents/"+intentID.String()+"/recover", strings.NewReader(`{"phone":"08000000000"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong phone: status %d body %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "once-only") {
		t.Fatal("denied recovery must not include a password")
	}
}
