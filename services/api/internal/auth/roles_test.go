package auth

import "testing"

func TestParseInviteRole(t *testing.T) {
	if _, ok := ParseInviteRole("manager"); ok {
		t.Fatal("manager is not a DB role")
	}
	if _, ok := ParseInviteRole("owner"); ok {
		t.Fatal("owner must not be granted via invite")
	}
	if _, ok := ParseInviteRole("agent"); ok {
		t.Fatal("agent is not a member role")
	}
	got, ok := ParseInviteRole("admin")
	if !ok || got != RoleAdmin {
		t.Fatalf("admin: %s %v", got, ok)
	}
	got, ok = ParseInviteRole("cashier")
	if !ok || got != RoleCashier {
		t.Fatal("cashier")
	}
	got, ok = ParseInviteRole("viewer")
	if !ok || got != RoleViewer {
		t.Fatal("viewer")
	}
}

func TestRBACMatrix(t *testing.T) {
	cases := []struct {
		role Role
		cred bool
		mem  bool
		org  bool
	}{
		{RoleOwner, true, true, true},
		{RoleAdmin, true, true, true},
		{RoleCashier, false, false, false},
		{RoleViewer, false, false, false},
	}
	for _, tc := range cases {
		if CanManageCredentials(tc.role) != tc.cred {
			t.Errorf("%s credentials: got %v want %v", tc.role, CanManageCredentials(tc.role), tc.cred)
		}
		if CanManageMembers(tc.role) != tc.mem {
			t.Errorf("%s members: got %v want %v", tc.role, CanManageMembers(tc.role), tc.mem)
		}
		if CanWriteOrg(tc.role) != tc.org {
			t.Errorf("%s org write: got %v want %v", tc.role, CanWriteOrg(tc.role), tc.org)
		}
	}
	if SupportSessionRole() != RoleViewer || CanWriteOrg(SupportSessionRole()) {
		t.Fatal("support session is a viewer and cannot write")
	}
}
