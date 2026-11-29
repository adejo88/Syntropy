package platformbilling

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/identity/local"
	"github.com/salanium/syntropy/services/api/internal/paystack"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

func TestCheckoutRejectsNonOwner(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenService(secret, secret, time.Hour, 24*time.Hour)
	orgID := uuid.New()
	userID := uuid.New()
	adminTok, _, err := tokens.IssueAccessFull(userID, orgID, auth.RoleAdmin, "admin@example.com", "member", false)
	if err != nil {
		t.Fatal(err)
	}
	ownerTok, _, err := tokens.IssueAccessFull(userID, orgID, auth.RoleOwner, "owner@example.com", "member", true)
	if err != nil {
		t.Fatal(err)
	}
	h := NewOwnerHandler(NewOwner(nil, paystack.NewClient(true), OwnerConfig{Open: true, Secret: "sk_test"}))
	r := chi.NewRouter()
	r.Use(middleware.Authenticate(local.New(auth.NewService(nil, tokens), tokens)))
	r.Post("/v1/orgs/me/billing/checkout", h.Checkout)
	r.Post("/v1/orgs/me/billing/cancel", h.Cancel)

	for _, tok := range []string{adminTok, ownerTok} {
		req := httptest.NewRequest(http.MethodPost, "/v1/orgs/me/billing/checkout", strings.NewReader(`{"plan_code":"growth-monthly"}`))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/orgs/me/billing/cancel", nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cancel %d", rec.Code)
	}
}

func TestWebhookRejectsBadSignature(t *testing.T) {
	h := NewOwnerHandler(NewOwner(nil, paystack.NewClient(true), OwnerConfig{Open: true, Secret: "sk_test_platform"}))
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/platform/paystack", strings.NewReader(`{"event":"charge.success","data":{}}`))
	req.Header.Set("x-paystack-signature", "nope")
	rec := httptest.NewRecorder()
	h.Webhook(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", rec.Code)
	}
}
