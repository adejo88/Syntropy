package fleet

import (
	"strings"
	"testing"
)

func TestDeleteRouterNASSQLKeepsCGNAT(t *testing.T) {
	for _, want := range []string{"router_id = $1", "org_id = $2", "'0.0.0.0/0'", "'syntropy-cgnat'"} {
		if !strings.Contains(deleteRouterNASSQL, want) {
			t.Errorf("deleteRouterNASSQL missing %q", want)
		}
	}
}
