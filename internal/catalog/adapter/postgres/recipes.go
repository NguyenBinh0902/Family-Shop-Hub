package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/catalog/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
)

// Recipes implements app.RecipeRepository.
type Recipes struct{ q *sqlcgen.Queries }

// NewRecipes returns the recipe repository on tx.
func NewRecipes(tx pgx.Tx) Recipes { return Recipes{sqlcgen.New(tx)} }

// Lines implements app.RecipeRepository.
func (r Recipes) Lines(ctx context.Context, householdID, storeID uuid.UUID, productIDs []uuid.UUID) (map[uuid.UUID][]domain.Ingredient, error) {
	rows, err := r.q.ListRecipeLines(ctx, sqlcgen.ListRecipeLinesParams{HouseholdID: householdID, StoreID: storeID, ProductIds: productIDs})
	if err != nil {
		return nil, wrap("list recipe lines", err)
	}
	out := map[uuid.UUID][]domain.Ingredient{}
	for _, row := range rows {
		out[row.ProductID] = append(out[row.ProductID], domain.Ingredient{ProductID: row.IngredientID, Quantity: kernel.Quantity(row.Quantity)})
	}
	return out, nil
}

// Replace implements app.RecipeRepository.
func (r Recipes) Replace(ctx context.Context, householdID, storeID uuid.UUID, rec domain.Recipe) error {
	err := r.q.DeleteRecipe(ctx, sqlcgen.DeleteRecipeParams{HouseholdID: householdID, StoreID: storeID, ProductID: rec.ProductID})
	if err != nil || len(rec.Lines) == 0 {
		return wrap("delete recipe", err)
	}
	ids := make([]uuid.UUID, 0, len(rec.Lines))
	quantities := make([]int64, 0, len(rec.Lines))
	for _, l := range rec.Lines {
		ids = append(ids, l.ProductID)
		quantities = append(quantities, int64(l.Quantity))
	}
	return wrap("insert recipe lines", r.q.InsertRecipeLines(ctx, sqlcgen.InsertRecipeLinesParams{
		HouseholdID: householdID, StoreID: storeID, ProductID: rec.ProductID, IngredientIds: ids, Quantities: quantities,
	}))
}
