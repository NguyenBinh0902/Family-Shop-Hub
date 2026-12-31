// Package postgres implements the catalog repositories with sqlc.
package postgres

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"familyshop-hub/internal/catalog/app"
	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
)

// Constraint names from db/migrations, turned into errors on the field the
// user can fix.
var constraintErrors = map[string]error{
	"products_active_name":      domain.ErrNameTaken,
	"products_sku":              domain.ErrSKUTaken,
	"categories_store_name":     domain.ErrCategoryNameTaken,
	"option_groups_active_name": domain.ErrOptionGroupNameTaken,
	// An ingredient of an option or a recipe stays (M7 plan Q7).
	"option_ingredients_household_id_store_id_product_id_fkey": domain.ErrProductIsIngredient,
	"recipe_lines_household_id_store_id_ingredient_id_fkey":    domain.ErrProductIsIngredient,
	"open_order_lines_household_id_store_id_product_id_fkey":   domain.ErrProductInOpenOrder,
	"products_household_id_store_id_category_id_fkey": kernel.NewValidationError(kernel.FieldError{
		Field: "categoryId", Message: "Hãy chọn một nhóm của cửa hàng",
	}),
}

func wrap(op string, err error) error {
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("%s: %w", op, app.ErrNotFound)
	case errors.As(err, &pgErr) && constraintErrors[pgErr.ConstraintName] != nil:
		return constraintErrors[pgErr.ConstraintName]
	default:
		return fmt.Errorf("%s: %w", op, err)
	}
}

// exactlyOne turns a statement that touched no row into ErrNotFound.
func exactlyOne(op string, n int64, err error) error {
	if err == nil && n != 1 {
		err = pgx.ErrNoRows
	}
	return wrap(op, err)
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
