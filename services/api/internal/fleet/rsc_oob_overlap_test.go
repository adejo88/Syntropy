package fleet

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The OOB address must never be added unconditionally: on a WAN leased from
// 192.168.88.0/24 it steals the upstream gateway (L009 lab, 2026-10-31).
func TestMgmtOOBSkippedOnWANOverlap(t *testing.T) {
	var b strings.Builder
	writeMgmtOOB(&b, "ether2")
	out := b.String()
	for _, want := range []string{
		":global synOOBClash false",
		"/ip address find where interface!=bridge-syntropy-mgmt",
		"($ip in 192.168.88.0/24)",
		"/ip dhcp-client get $c gateway",
		":if ($synOOBClash) do={",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	add := "/ip address add address=192.168.88.1/24 interface=bridge-syntropy-mgmt"
	check := strings.Index(out, ":global synOOBClash false")
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), add) {
			t.Errorf("unguarded OOB address add: %s", line)
		}
	}
	if i := strings.Index(out, add); i < 0 || i < check {
		t.Errorf("OOB add must come after the overlap check")
	}
	files, _ := filepath.Glob("testdata/golden/*.rsc")
	for _, f := range files {
		data, _ := os.ReadFile(f)
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), add) {
				t.Errorf("%s: unguarded OOB add", f)
			}
		}
	}
}
