package permission

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"familyshop-hub/internal/platform/tenant"
)

func scope(role tenant.Role) tenant.Scope {
	return tenant.Scope{HouseholdID: uuid.New(), StoreID: uuid.New(), UserID: uuid.New(), Role: role}
}

// TestCan_MatchesDocumentedMatrix reads the table itself, so changing the
// document without the code, or the reverse, fails.
func TestCan_MatchesDocumentedMatrix(t *testing.T) {
	doc, err := os.ReadFile("../../../docs/roles-permissions.md")
	if err != nil {
		t.Fatal(err)
	}
	roles := []tenant.Role{tenant.RoleOwner, tenant.RoleManager, tenant.RoleStaff}
	documented := map[Permission]bool{}

	for line := range strings.Lines(string(doc)) {
		cells := strings.Split(strings.TrimSpace(line), "|")
		// | `code` | description | OWNER | MANAGER | STAFF |
		if len(cells) != 7 {
			continue
		}
		code := strings.TrimSpace(cells[1])
		if !strings.HasPrefix(code, "`") || !strings.Contains(code, ".") {
			continue
		}
		perm := Permission(strings.Trim(code, "`"))
		documented[perm] = true
		for i, role := range roles {
			var want bool
			switch cell := strings.TrimSpace(cells[3+i]); {
			case cell == "Có", strings.HasPrefix(cell, "Đến mức trần"):
				want = true
			case cell == "Không":
			default:
				t.Fatalf("%s/%s: unknown cell %q", perm, role, cell)
			}
			if got := Can(scope(role), perm); got != want {
				t.Errorf("Can(%s, %s) = %v, document says %v", role, perm, got, want)
			}
		}
	}

	if len(documented) != 20 {
		t.Errorf("parsed %d permissions from the document, want 20", len(documented))
	}
	for perm := range minRole {
		if !documented[perm] {
			t.Errorf("%s is in the code but not in the document", perm)
		}
	}
}

func TestCan_DeniesMalformedScopes(t *testing.T) {
	without := func(role tenant.Role, change func(*tenant.Scope)) tenant.Scope {
		s := scope(role)
		change(&s)
		return s
	}
	tests := []struct {
		name  string
		scope tenant.Scope
		perm  Permission
	}{
		{"zero scope", tenant.Scope{}, StockView},
		{"unknown role", scope(tenant.RoleUnknown), StockView},
		{"role out of range", scope(tenant.Role(99)), StockView},
		{"unknown permission, even for the owner", scope(tenant.RoleOwner), "nope"},
		{"owner without household", without(tenant.RoleOwner, func(s *tenant.Scope) { s.HouseholdID = uuid.Nil }), StockView},
		{"owner without user", without(tenant.RoleOwner, func(s *tenant.Scope) { s.UserID = uuid.Nil }), StockView},
		{"manager without store", without(tenant.RoleManager, func(s *tenant.Scope) { s.StoreID = uuid.Nil }), StockView},
		{"staff without store", without(tenant.RoleStaff, func(s *tenant.Scope) { s.StoreID = uuid.Nil }), StockView},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if Can(tt.scope, tt.perm) {
				t.Error("allowed, want denied")
			}
		})
	}

	owner := without(tenant.RoleOwner, func(s *tenant.Scope) { s.StoreID = uuid.Nil })
	if !Can(owner, MemberManage) {
		t.Error("an owner acts at household level and needs no store")
	}
}
