package ros

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The Configuration plan (services/api fleet.BuildStage2Plan) emits these
// menus. A menu missing here fails every apply with "menu forbidden".
func TestValidateOpsAllowsConfigurationPlanMenus(t *testing.T) {
	ops := []Op{
		{Menu: "/system/clock", Action: OpSet, Params: map[string]string{"time-zone-name": "Africa/Lagos"}},
		{Menu: "/system/ntp/client", Action: OpSet, Params: map[string]string{"enabled": "yes"}},
		{Menu: "/system/ntp/client/servers", Action: OpRemoveWhere, Match: map[string]string{"address": "pool.ntp.org"}},
		{Menu: "/system/ntp/client/servers", Action: OpAdd, Params: map[string]string{"address": "pool.ntp.org"}},
		{Menu: "/ip/dhcp-client", Action: OpSet, Match: map[string]string{"interface": "ether1"}, Params: map[string]string{"disabled": "yes"}},
		{Menu: "/ip/route", Action: OpRemoveWhere, Match: map[string]string{"comment": "syntropy-wan-default"}},
		{Menu: "/ip/route", Action: OpAdd, Params: map[string]string{"dst-address": "0.0.0.0/0", "gateway": "203.0.113.1", "comment": "syntropy-wan-default"}},
		{Menu: "/interface/pppoe-client", Action: OpRemoveWhere, Match: map[string]string{"comment": "syntropy-wan-pppoe"}},
		{Menu: "/radius", Action: OpRemoveWhere, Match: map[string]string{"comment": "syntropy-radius"}},
		{Menu: "/radius", Action: OpAdd, Params: map[string]string{"service": "hotspot", "address": "10.0.0.1", "secret": "s", "comment": "syntropy-radius"}},
		{Menu: "/radius", Action: OpRemoveWhere, Match: map[string]string{"comment": "syntropy-coa-source"}},
		{Menu: "/radius", Action: OpAdd, Params: map[string]string{"service": "login", "address": "10.0.0.1", "secret": "s", "comment": "syntropy-coa-source"}},
	}
	for i, op := range ops {
		if err := ValidateOps([]Op{op}); err != nil {
			t.Errorf("op %d %s %s rejected: %v", i, op.Menu, op.Action, err)
		}
	}
}

// /radius stays guarded: only Syntropy-owned rows, never an arbitrary row.
func TestValidateOpsRadiusGuard(t *testing.T) {
	bad := []Op{
		{Menu: "/radius", Action: OpAdd, Params: map[string]string{"service": "hotspot", "address": "198.51.100.9", "secret": "s"}},
		{Menu: "/radius", Action: OpAdd, Params: map[string]string{"service": "hotspot", "address": "198.51.100.9", "secret": "s", "comment": "other"}},
		{Menu: "/radius", Action: OpRemoveWhere, Match: map[string]string{"address": "198.51.100.9"}},
		{Menu: "/radius", Action: OpRemoveWhere, Match: map[string]string{"comment": "syntropy-radius", "address": "x"}},
		{Menu: "/radius", Action: OpSet, Match: map[string]string{"comment": "syntropy-radius"}, Params: map[string]string{"address": "198.51.100.9"}},
	}
	for i, op := range bad {
		if err := ValidateOps([]Op{op}); err == nil || !strings.Contains(err.Error(), "forbidden") {
			t.Errorf("bad radius op %d accepted: %v", i, err)
		}
	}
}

func TestBenignAddTrapInterfaceList(t *testing.T) {
	for _, msg := range []string{
		"failure: already have interface list with such name",
		"failure: already have interface list with name MGMT",
	} {
		if !benignAddTrap(msg) {
			t.Errorf("re-apply of MGMT list must converge: %q", msg)
		}
	}
	if benignAddTrap("failure: already have such address") {
		t.Error("address collision must stay a failure")
	}
}

// Drift guard: every menu the API's Configuration plan builds must be
// executable here. Reads the sibling source in the monorepo.
func TestConfigurationPlanMenusAllowedDriftGuard(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "api", "internal", "fleet", "stage2_plan.go"))
	if err != nil {
		t.Skipf("api source not present: %v", err)
	}
	re := regexp.MustCompile(`(rmWhere|addOp|setOp)\("(/[a-z0-9/-]+)"`)
	seen := 0
	for _, m := range re.FindAllStringSubmatch(string(src), -1) {
		seen++
		menu := m[2]
		if menu == "/radius" {
			continue // guarded by comment, see TestValidateOpsRadiusGuard
		}
		if _, ok := allowedMenus[menu]; !ok {
			t.Errorf("Configuration plan uses %s (%s) but hub-agent forbids it", menu, m[1])
		}
	}
	if seen < 20 {
		t.Fatalf("parsed only %d plan ops; regex drifted", seen)
	}
}
