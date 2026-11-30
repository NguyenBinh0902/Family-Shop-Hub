package kernel

// Role is a member's role (roles-permissions.md). The zero value is invalid.
type Role int

// Roles.
const (
	RoleUnknown Role = iota
	RoleOwner        // Chủ hộ: household level, every store
	RoleManager      // Quản lý: one store
	RoleStaff        // Nhân viên: one store
)

var roleNames = map[Role]string{
	RoleOwner:   "OWNER",
	RoleManager: "MANAGER",
	RoleStaff:   "STAFF",
}

// String returns the code used in the database and API ("OWNER").
func (r Role) String() string {
	if s, ok := roleNames[r]; ok {
		return s
	}
	return "UNKNOWN"
}

// ParseRole converts a role code back to a Role; ok is false if s is unknown.
func ParseRole(s string) (r Role, ok bool) {
	for role, name := range roleNames {
		if name == s {
			return role, true
		}
	}
	return RoleUnknown, false
}
