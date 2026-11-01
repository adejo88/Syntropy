package agents

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

func withRole(role auth.Role) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/v1/agents", nil)
	return req.WithContext(middleware.WithPrincipal(req.Context(), &auth.Claims{
		UserID: uuid.New(), OrgID: uuid.New(), Role: role, Typ: "member",
	}))
}

func TestAgentListRequiresWriter(t *testing.T) {
	h := NewHandler(NewService(nil, nil))
	for _, role := range []auth.Role{auth.RoleCashier, auth.RoleViewer} {
		rec := httptest.NewRecorder()
		h.List(rec, withRole(role))
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "AUTH_FORBIDDEN") {
			t.Fatalf("%s list %d %s", role, rec.Code, rec.Body.String())
		}
	}
}

func TestCashierAndViewerCannotCreateAgent(t *testing.T) {
	h := NewHandler(NewService(nil, nil))
	body := `{"name":"Ada","phone":"08031234567","pin":"123456"}`
	for _, role := range []auth.Role{auth.RoleCashier, auth.RoleViewer} {
		req := httptest.NewRequest(http.MethodPost, "/v1/agents", strings.NewReader(body))
		req = req.WithContext(middleware.WithPrincipal(req.Context(), &auth.Claims{
			UserID: uuid.New(), OrgID: uuid.New(), Role: role, Typ: "member",
		}))
		rec := httptest.NewRecorder()
		h.Create(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s create %d %s", role, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "123456") {
			t.Fatal("pin echoed in the error response")
		}
	}
}
