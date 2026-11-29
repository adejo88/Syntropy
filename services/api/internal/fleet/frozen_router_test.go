package fleet

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/salanium/syntropy/services/api/internal/auth"
)

// The frozen live router must refuse delete and every config push before any
// database or hub access (a nil pool proves nothing else ran).
func TestFrozenRouterRefusesDeleteAndPushes(t *testing.T) {
	s := NewService(nil, nil, nil, "", "", "", "", "")
	ctx := context.Background()
	org := uuid.MustParse("506a3ec4-2337-492c-9897-8a0d213bace8")
	frozen := uuid.MustParse(liveBootstrapFrozenRouter)

	if err := s.DeleteRouter(ctx, org, frozen, uuid.New(), auth.RoleOwner); !errors.Is(err, ErrBootstrapFrozen) {
		t.Fatalf("DeleteRouter: got %v, want ErrBootstrapFrozen", err)
	}
	if _, err := s.PushRouterOps(ctx, org, frozen, auth.RoleOwner, RebootOps()); !errors.Is(err, ErrBootstrapFrozen) {
		t.Fatalf("PushRouterOps: got %v, want ErrBootstrapFrozen", err)
	}
	if _, err := s.PushGuardedAdminDisable(ctx, org, frozen); !errors.Is(err, ErrBootstrapFrozen) {
		t.Fatalf("PushGuardedAdminDisable: got %v, want ErrBootstrapFrozen", err)
	}
}

func TestFrozenRouterErrorMapsTo409(t *testing.T) {
	rec := httptest.NewRecorder()
	writeFleetErr(rec, ErrBootstrapFrozen)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "BOOTSTRAP_FROZEN") {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}
