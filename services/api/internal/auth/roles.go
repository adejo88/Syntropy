package auth

// Role is an org membership role.
type Role string

const (
	RoleOwner   Role = "owner"
	RoleAdmin   Role = "admin"
	RoleCashier Role = "cashier"
	RoleViewer  Role = "viewer"
)

// CanManageCredentials is owner/admin only.
func CanManageCredentials(r Role) bool {
	return r == RoleOwner || r == RoleAdmin
}

// CanManageMembers is owner/admin.
func CanManageMembers(r Role) bool {
	return r == RoleOwner || r == RoleAdmin
}

// CanWriteOrg is owner/admin for org profile patches.
func CanWriteOrg(r Role) bool {
	return r == RoleOwner || r == RoleAdmin
}
