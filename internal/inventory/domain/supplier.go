package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// Supplier is someone the household buys from. Suppliers belong to the
// household, so every store sees the same list (domain/inventory.md).
type Supplier struct {
	ID          uuid.UUID
	HouseholdID uuid.UUID
	Name        string
	Phone       kernel.Phone // "" when unknown; not unique (Q10)
	Address     string
	Note        string
	CreatedAt   time.Time
}

// NewSupplier validates a supplier form, reporting every problem at once.
func NewSupplier(id, householdID uuid.UUID, name, phone, address, note string, now time.Time) (Supplier, error) {
	var f fieldErrors
	s := Supplier{
		ID: id, HouseholdID: householdID, CreatedAt: now,
		Name:    f.text("name", name, 1, 120),
		Address: f.text("address", address, 0, 200),
		Note:    f.text("note", note, 0, 500),
	}
	if p := strings.TrimSpace(phone); p != "" {
		var err error
		if s.Phone, err = kernel.ParsePhone(p); err != nil {
			f.add("phone", "Số điện thoại không đúng định dạng")
		}
	}
	return s, f.err()
}
