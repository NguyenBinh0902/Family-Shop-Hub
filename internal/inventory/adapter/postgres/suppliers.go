package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/inventory/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
)

// Suppliers stores the household's suppliers.
type Suppliers struct{ q *sqlcgen.Queries }

// NewSuppliers returns Suppliers on a transaction.
func NewSuppliers(tx pgx.Tx) Suppliers { return Suppliers{sqlcgen.New(tx)} }

func toSupplier(r sqlcgen.Supplier) domain.Supplier {
	return domain.Supplier{ID: r.ID, HouseholdID: r.HouseholdID, Name: r.Name, Phone: kernel.Phone(value(r.Phone)),
		Address: r.Address, Note: r.Note, CreatedAt: r.CreatedAt}
}

// Create implements app.SupplierRepository.
func (r Suppliers) Create(ctx context.Context, s domain.Supplier) error {
	return wrap("create supplier", r.q.CreateSupplier(ctx, sqlcgen.CreateSupplierParams{
		ID: s.ID, HouseholdID: s.HouseholdID, Name: s.Name, Phone: nullable(s.Phone.String()),
		Address: s.Address, Note: s.Note, CreatedAt: s.CreatedAt,
	}))
}

// Get implements app.SupplierRepository.
func (r Suppliers) Get(ctx context.Context, householdID, id uuid.UUID) (domain.Supplier, error) {
	row, err := r.q.GetSupplier(ctx, sqlcgen.GetSupplierParams{HouseholdID: householdID, ID: id})
	if err != nil {
		return domain.Supplier{}, wrap("get supplier", err)
	}
	return toSupplier(row), nil
}

// List implements app.SupplierRepository.
func (r Suppliers) List(ctx context.Context, householdID uuid.UUID, q string) ([]domain.Supplier, error) {
	rows, err := r.q.ListSuppliers(ctx, sqlcgen.ListSuppliersParams{HouseholdID: householdID, Q: nullable(q)})
	if err != nil {
		return nil, wrap("list suppliers", err)
	}
	out := make([]domain.Supplier, 0, len(rows))
	for _, row := range rows {
		out = append(out, toSupplier(row))
	}
	return out, nil
}
