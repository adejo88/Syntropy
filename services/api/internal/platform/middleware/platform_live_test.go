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

func TestRequireLivePlatformAdmin(t *testing.T) {
	claims := &auth.Claims{UserID: uuid.New(), OrgID: uuid.New(), Role: auth.RoleOwner, Typ: "member", Plat: true}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	run := func(lookup PlatformAdminLookup, withClaims bool) int {
		req := httptest.NewRequest(http.MethodGet, "/v1/platform/orgs", nil)
		if withClaims {
			req = req.WithContext(WithPrincipal(req.Context(), claims))
		}
		rec := httptest.NewRecorder()
		RequirePlatformAdmin()(RequireLivePlatformAdmin(lookup)(next)).ServeHTTP(rec, req)
		return rec.Code
	}
	still := func(context.Context, uuid.UUID) (bool, error) { return true, nil }
	revoked := func(context.Context, uuid.UUID) (bool, error) { return false, nil }
	broken := func(context.Context, uuid.UUID) (bool, error) { return false, errors.New("db down") }

	if got := run(still, true); got != http.StatusOK {
		t.Fatalf("live admin: %d", got)
	}
	if got := run(revoked, true); got != http.StatusForbidden {
		t.Fatalf("revoked admin with a valid plat token: %d, want 403", got)
	}
	if got := run(broken, true); got != http.StatusServiceUnavailable {
		t.Fatalf("lookup error must fail closed: %d", got)
	}
	if got := run(still, false); got != http.StatusUnauthorized {
		t.Fatalf("no principal: %d", got)
	}
	var seen uuid.UUID
	spy := func(_ context.Context, id uuid.UUID) (bool, error) { seen = id; return true, nil }
	run(spy, true)
	if seen != claims.UserID {
		t.Fatal("lookup must use the token's user id")
	}
}
