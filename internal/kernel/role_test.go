package kernel

import "testing"

func TestRole_StringAndParse(t *testing.T) {
	for _, r := range []Role{RoleOwner, RoleManager, RoleStaff} {
		if got, ok := ParseRole(r.String()); !ok || got != r {
			t.Errorf("ParseRole(%q) = %v, %v", r.String(), got, ok)
		}
	}
	for _, s := range []string{"ADMIN", "", "owner", "UNKNOWN"} {
		if _, ok := ParseRole(s); ok {
			t.Errorf("ParseRole accepted %q", s)
		}
	}
	if RoleUnknown.String() != "UNKNOWN" {
		t.Error("zero Role should be UNKNOWN")
	}
}
