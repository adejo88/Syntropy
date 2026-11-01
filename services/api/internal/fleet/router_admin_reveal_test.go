package fleet

import (
	"testing"

	"github.com/salanium/syntropy/services/api/internal/auth"
)

func TestCanRevealRouterAdminOwnerOnly(t *testing.T) {
	if !CanRevealRouterAdmin(auth.RoleOwner) {
		t.Fatal("owner must be allowed")
	}
	for _, r := range []auth.Role{auth.RoleAdmin, auth.Role("viewer"), auth.Role("member"), auth.Role("")} {
		if CanRevealRouterAdmin(r) {
			t.Fatalf("role %q must not reveal router admin", r)
		}
	}
}
