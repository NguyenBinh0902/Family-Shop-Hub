package domain

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestNewCapabilitySet(t *testing.T) {
	base := []string{"core.catalog", "core.cashbook"}
	with := func(extra ...string) []string { return append(slices.Clone(base), extra...) }
	tests := []struct {
		name  string
		codes []string
		error string // substring; "" means valid
	}{
		{"minimal", base, ""},
		{"full milk tea", with("core.pos", "core.customer", "inv.quantity", "fnb.options", "fnb.recipe"), ""},
		{"unknown", with("pos.magic"), `unknown capability "pos.magic"`},
		{"twice", with("core.catalog"), "listed twice"},
		{"missing dependency", with("core.customer"), `"core.customer" needs "core.pos"`},
		{"missing second dependency", with("core.pos", "inv.serial", "serial.deposit"), `"serial.deposit" needs "core.customer"`},
		{"recipe needs options", with("core.pos", "inv.quantity", "fnb.recipe"), `"fnb.recipe" needs "fnb.options"`},
		{"catalog is always on", []string{"core.cashbook"}, `"core.catalog" is always on`},
		{"cashbook is always on", []string{"core.catalog"}, `"core.cashbook" is always on`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set, err := NewCapabilitySet(tt.codes)
			if tt.error == "" {
				if err != nil {
					t.Fatal(err)
				}
				for _, c := range tt.codes {
					if !set.Has(Capability(c)) {
						t.Errorf("set lacks %s", c)
					}
				}
				if set.Has(FnbTable) {
					t.Error("set has a capability it was not given")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.error) {
				t.Errorf("err = %v, want it to mention %s", err, tt.error)
			}
		})
	}
}

func TestCapabilitySet_AllIsSortedCopy(t *testing.T) {
	set, err := NewCapabilitySet([]string{"core.pos", "core.cashbook", "core.catalog"})
	if err != nil {
		t.Fatal(err)
	}
	all := set.All()
	if !slices.IsSorted(all) || len(all) != 3 {
		t.Errorf("All = %v", all)
	}
	all[0] = "changed"
	if !set.Has(CoreCashbook) {
		t.Error("All exposes the set's own slice")
	}
	if (CapabilitySet{}).Has(CoreCatalog) {
		t.Error("the zero set has a capability")
	}
}

// TestCapabilities_MatchDocument compares the list, the dependencies and the
// milestones with the table in docs/store-types.md.
func TestCapabilities_MatchDocument(t *testing.T) {
	doc, err := os.ReadFile("../../../docs/store-types.md")
	if err != nil {
		t.Fatal(err)
	}
	documented := map[Capability]bool{}
	for line := range strings.Lines(string(doc)) {
		cells := strings.Split(strings.TrimSpace(line), "|")
		// | `code` | name | description | dependencies | milestone |
		if len(cells) != 7 || !strings.HasPrefix(strings.TrimSpace(cells[1]), "`") || !strings.HasPrefix(strings.TrimSpace(cells[5]), "M") {
			continue
		}
		c := Capability(strings.Trim(strings.TrimSpace(cells[1]), "`"))
		documented[c] = true
		if !c.Known() {
			t.Errorf("%s is documented but not implemented", c)
			continue
		}
		var deps []Capability
		for _, f := range strings.Split(cells[4], ",") {
			if f = strings.Trim(strings.TrimSpace(f), "`"); strings.Contains(f, ".") {
				deps = append(deps, Capability(f))
			}
		}
		if got := capabilities[c].dependsOn; !slices.Equal(got, deps) {
			t.Errorf("%s depends on %v, document says %v", c, got, deps)
		}
		if c.Name() == "" || c.Description() == "" {
			t.Errorf("%s has no Vietnamese name or description", c)
		}
	}
	if len(documented) != 11 || len(capabilities) != 11 {
		t.Errorf("documented %d, implemented %d, want 11 each", len(documented), len(capabilities))
	}
}
