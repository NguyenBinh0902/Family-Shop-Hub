package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/catalog/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/catalog/app"
)

// Categories implements app.CategoryRepository.
type Categories struct{ q *sqlcgen.Queries }

// NewCategories returns the category repository on tx.
func NewCategories(tx pgx.Tx) Categories { return Categories{sqlcgen.New(tx)} }

func toCategory(row sqlcgen.Category) app.Category {
	return app.Category{
		ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, Name: row.Name,
		SortOrder: int(row.SortOrder), CreatedAt: row.CreatedAt,
	}
}

// Create implements app.CategoryRepository.
func (r Categories) Create(ctx context.Context, c app.Category) error {
	return wrap("create category", r.q.CreateCategory(ctx, sqlcgen.CreateCategoryParams{
		ID: c.ID, HouseholdID: c.HouseholdID, StoreID: c.StoreID, Name: c.Name, SortOrder: int32(c.SortOrder), CreatedAt: c.CreatedAt,
	}))
}

// Get implements app.CategoryRepository.
func (r Categories) Get(ctx context.Context, householdID, storeID, id uuid.UUID) (app.Category, error) {
	row, err := r.q.GetCategory(ctx, sqlcgen.GetCategoryParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	return toCategory(row), wrap("get category", err)
}

// List implements app.CategoryRepository.
func (r Categories) List(ctx context.Context, householdID, storeID uuid.UUID) ([]app.Category, error) {
	rows, err := r.q.ListCategories(ctx, sqlcgen.ListCategoriesParams{HouseholdID: householdID, StoreID: storeID})
	if err != nil {
		return nil, wrap("list categories", err)
	}
	out := make([]app.Category, 0, len(rows))
	for _, row := range rows {
		out = append(out, toCategory(row))
	}
	return out, nil
}

// Rename implements app.CategoryRepository.
func (r Categories) Rename(ctx context.Context, householdID, storeID, id uuid.UUID, name string) error {
	n, err := r.q.RenameCategory(ctx, sqlcgen.RenameCategoryParams{HouseholdID: householdID, StoreID: storeID, ID: id, Name: name})
	return exactlyOne("rename category", n, err)
}

// Delete implements app.CategoryRepository.
func (r Categories) Delete(ctx context.Context, householdID, storeID, id uuid.UUID) error {
	n, err := r.q.DeleteCategory(ctx, sqlcgen.DeleteCategoryParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	return exactlyOne("delete category", n, err)
}

// SetOrder implements app.CategoryRepository.
func (r Categories) SetOrder(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error {
	_, err := r.q.SetCategoryOrder(ctx, sqlcgen.SetCategoryOrderParams{HouseholdID: householdID, StoreID: storeID, Ids: ids})
	return wrap("order categories", err)
}

// NextSortOrder implements app.CategoryRepository.
func (r Categories) NextSortOrder(ctx context.Context, householdID, storeID uuid.UUID) (int, error) {
	n, err := r.q.NextCategorySortOrder(ctx, sqlcgen.NextCategorySortOrderParams{HouseholdID: householdID, StoreID: storeID})
	return int(n), wrap("next category position", err)
}
