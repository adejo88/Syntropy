package reports

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

func TestFinanceReportReadsRequireWriter(t *testing.T) {
	h := NewHandler(NewService(nil))
	calls := []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request)
	}{
		{"expenses", h.ListExpenses},
		{"pnl", h.PnL},
		{"revenue", h.Revenue},
	}
	for _, role := range []auth.Role{auth.RoleCashier, auth.RoleViewer} {
		for _, call := range calls {
			req := httptest.NewRequest(http.MethodGet, "/v1/reports/"+call.name, nil)
			req = req.WithContext(middleware.WithPrincipal(req.Context(), &auth.Claims{
				UserID: uuid.New(), OrgID: uuid.New(), Role: role, Typ: "member",
			}))
			rec := httptest.NewRecorder()
			call.fn(rec, req)
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "AUTH_FORBIDDEN") {
				t.Fatalf("%s %s: %d %s", role, call.name, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestCashierCannotCreateExpense(t *testing.T) {
	h := NewHandler(NewService(nil))
	body := `{"category":"other","title":"Fuel","amount_kobo":100,"expense_date":"2026-10-01","notes":"","evidence_reference":"slip"}`
	for _, role := range []auth.Role{auth.RoleCashier, auth.RoleViewer} {
		req := httptest.NewRequest(http.MethodPost, "/v1/expenses", strings.NewReader(body))
		req.Header.Set("Idempotency-Key", "key-1")
		req = req.WithContext(middleware.WithPrincipal(req.Context(), &auth.Claims{
			UserID: uuid.New(), OrgID: uuid.New(), Role: role, Typ: "member",
		}))
		rec := httptest.NewRecorder()
		h.CreateExpense(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s create %d %s", role, rec.Code, rec.Body.String())
		}
	}
}
