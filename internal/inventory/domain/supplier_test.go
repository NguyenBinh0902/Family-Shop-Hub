package domain_test

import (
	"slices"
	"strings"
	"testing"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
)

func TestNewSupplier(t *testing.T) {
	id := kernel.NewID()
	s, err := domain.NewSupplier(id, household, " Đại lý sữa Hà Nội ", " 0912 345 678 ", " Chợ Đồng Xuân ", "", now)
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != id || s.HouseholdID != household || s.Name != "Đại lý sữa Hà Nội" || s.Phone != "0912345678" ||
		s.Address != "Chợ Đồng Xuân" || s.CreatedAt != now {
		t.Errorf("supplier = %+v", s)
	}
	if s, err := domain.NewSupplier(id, household, "Chợ đầu mối", " ", "", "", now); err != nil || s.Phone != "" {
		t.Errorf("no phone: %+v %v", s, err)
	}
	_, err = domain.NewSupplier(id, household, "", "123", strings.Repeat("a", 201), strings.Repeat("b", 501), now)
	if got := fieldsOf(t, err); !slices.Equal(got, []string{"address", "name", "note", "phone"}) {
		t.Errorf("fields = %v", got)
	}
}
