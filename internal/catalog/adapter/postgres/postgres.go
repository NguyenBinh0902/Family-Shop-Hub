// Package postgres implements the catalog repositories with sqlc.
package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/catalog/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/catalog/app"
)

// Categories implements app.CategoryRepository.
type Categories struct{ q *sqlcgen.Queries }

// NewCategories returns the category repository on tx.
func NewCategories(tx pgx.Tx) Categories { return Categories{sqlcgen.New(tx)} }

// Create implements app.CategoryRepository.
func (r Categories) Create(ctx context.Context, c app.Category) error {
	err := r.q.CreateCategory(ctx, sqlcgen.CreateCategoryParams{
		ID: c.ID, HouseholdID: c.HouseholdID, StoreID: c.StoreID, Name: c.Name, SortOrder: int32(c.SortOrder), CreatedAt: c.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("create category: %w", err)
	}
	return nil
}
