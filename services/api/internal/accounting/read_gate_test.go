package accounting

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

func TestFinanceReadsRequireWriter(t *testing.T) {
	h := NewHandler(NewService(nil))
	calls := []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request)
	}{
		{"summary", h.Summary},
		{"journals", h.Journal},
		{"exceptions", h.Exceptions},
		{"receipts", h.Receipts},
		{"settlements", h.Settlements},
		{"export", h.Export},
	}
	for _, role := range []auth.Role{auth.RoleCashier, auth.RoleViewer} {
		for _, call := range calls {
			req := httptest.NewRequest(http.MethodGet, "/v1/finance/"+call.name, nil)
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
