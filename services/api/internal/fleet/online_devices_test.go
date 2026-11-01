package fleet

import (
	"strings"
	"testing"
)

// Org scoping: the router must belong to the caller's org and entitlement
// details only join within that org (radacct has no org column).
func TestOnlineDevicesSQLScoping(t *testing.T) {
	for _, want := range []string{
		"r.org_id = $1",
		"e.org_id = $1",
		"ra.acctstoptime IS NULL",
		"host(ra.nasipaddress) = host(r.wg_allowed_ip)",
	} {
		if !strings.Contains(onlineDevicesSQL, want) {
			t.Fatalf("missing %q", want)
		}
	}
}
