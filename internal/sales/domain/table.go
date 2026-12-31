package domain

import (
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// TableStatus is whether a dining table is in use. The zero value is
// invalid.
type TableStatus int

// Table statuses. A table is archived, never deleted (M7 plan Q10).
const (
	TableUnknown TableStatus = iota
	TableActive
	TableArchived
)

// DiningTable is a table of a store with fnb.table (UC-17). It has at most
// one open order.
type DiningTable struct {
	ID, HouseholdID, StoreID uuid.UUID
	Name                     string
	SortOrder                int
	Status                   TableStatus
	CreatedAt                time.Time
}

// TableInput is a table form.
type TableInput struct {
	Name      string
	SortOrder int
	Archived  bool
}

// NewDiningTable checks a new table of the store.
func NewDiningTable(householdID, storeID uuid.UUID, name string, sortOrder int, at time.Time) (DiningTable, error) {
	t := DiningTable{ID: kernel.NewID(), HouseholdID: householdID, StoreID: storeID, Status: TableActive, CreatedAt: at}
	if err := t.Change(TableInput{Name: name, SortOrder: sortOrder}, false); err != nil {
		return DiningTable{}, err
	}
	return t, nil
}

// Change renames, reorders or archives the table. A table with an open
// order stays in use until the order is paid or deleted (Q10).
func (t *DiningTable) Change(in TableInput, hasOpenOrder bool) error {
	var f fieldErrors
	name := f.text("name", in.Name, 1, 30)
	if in.SortOrder < 0 || in.SortOrder > 10_000 {
		f.add("sortOrder", "Thứ tự không hợp lệ")
	}
	if err := f.err(); err != nil {
		return err
	}
	status := TableActive
	if in.Archived {
		if hasOpenOrder {
			return ErrTableBusy
		}
		status = TableArchived
	}
	t.Name, t.SortOrder, t.Status = name, in.SortOrder, status
	return nil
}
