package credentials

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

func TestPaystackPublicOmitsSecret(t *testing.T) {
	b, err := json.Marshal(PaystackPublic{PublicKey: "pk_test_public", WebhookURL: "https://example.test/hook"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "secret") || strings.Contains(string(b), "sk_") {
		t.Fatalf("GET body %s", b)
	}
}

func TestCredentialReadsRequireOwnerOrAdmin(t *testing.T) {
	h := NewHandler(NewService(nil, nil, "https://example.test"))
	calls := []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request)
	}{
		{"paystack", h.GetPaystack},
		{"comms", h.GetComms},
		{"providers", h.ListPaymentProviders},
	}
	for _, role := range []auth.Role{auth.RoleCashier, auth.RoleViewer} {
		for _, call := range calls {
			req := httptest.NewRequest(http.MethodGet, "/v1/orgs/me/"+call.name, nil)
			req = req.WithContext(middleware.WithPrincipal(req.Context(), &auth.Claims{
				UserID: uuid.New(), OrgID: uuid.New(), Role: role, Typ: "member",
			}))
			rec := httptest.NewRecorder()
			call.fn(rec, req)
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "AUTH_FORBIDDEN") {
				t.Fatalf("%s %s: %d %s", role, call.name, rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "sk_") {
				t.Fatalf("forbidden body leaked a secret field: %s", rec.Body.String())
			}
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/orgs/me/paystack", nil)
	rec := httptest.NewRecorder()
	h.GetPaystack(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous %d", rec.Code)
	}
}
