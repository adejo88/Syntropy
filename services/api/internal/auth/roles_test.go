package auth

import "testing"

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
}
