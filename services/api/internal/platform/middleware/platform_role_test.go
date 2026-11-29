package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
)

func TestRequireLivePlatformRoleAndRoleGate(t *testing.T) {
	claims := &auth.Claims{UserID: uuid.New(), OrgID: uuid.New(), Role: auth.RoleOwner, Typ: "member", Plat: true}
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	var denied string
	write := RequirePlatformRole(func(_ *http.Request, role string) { denied = role }, PlatformRoleSuperadmin)(ok)
	run := func(lookup PlatformRoleLookup, h http.Handler) int {
		req := httptest.NewRequest(http.MethodPost, "/v1/platform/orgs", nil)
		req = req.WithContext(WithPrincipal(req.Context(), claims))
		rec := httptest.NewRecorder()
		RequirePlatformAdmin()(RequireLivePlatformRole(lookup)(h)).ServeHTTP(rec, req)
		return rec.Code
	}
	role := func(r string, err error) PlatformRoleLookup {
		return func(context.Context, uuid.UUID) (string, error) { return r, err }
	}
	if got := run(role("superadmin", nil), write); got != http.StatusOK {
		t.Fatalf("superadmin write: %d", got)
	}
	if got := run(role("support", nil), ok); got != http.StatusOK {
		t.Fatalf("support read: %d", got)
	}
	if got := run(role("support", nil), write); got != http.StatusForbidden || denied != "support" {
		t.Fatalf("support write: %d denied=%q", got, denied)
	}
	if got := run(role("", nil), ok); got != http.StatusForbidden {
		t.Fatalf("revoked: %d", got)
	}
	if got := run(role("", errors.New("db down")), ok); got != http.StatusServiceUnavailable {
		t.Fatalf("lookup error: %d", got)
	}
	if got := run(role("owner", nil), ok); got != http.StatusForbidden {
		t.Fatalf("unknown role must fail closed: %d", got)
	}
}
