package domain

import "github.com/google/uuid"

// maxRecipeLines bounds a recipe (M7 plan Q7).
const maxRecipeLines = 30

// Recipe is what one serving of a product takes from stock (UC-11): its
// ingredients by name. No lines means no recipe.
type Recipe struct {
	ProductID uuid.UUID
	Lines     []Ingredient
}

// NewRecipe checks a recipe for product id of kind tracking (M7 plan Q7).
// Only a product without stock of its own has one, and its ingredients are
// QUANTITY products of the store, never itself: so a recipe never names a
// product that has one, and recipes cannot nest.
func NewRecipe(id uuid.UUID, tracking StockTracking, lines []IngredientInput, kinds IngredientKinds) (Recipe, error) {
	if tracking != StockTrackingNone && len(lines) > 0 {
		return Recipe{}, ErrRecipeNotAllowed
	}
	var f fieldErrors
	r := Recipe{ProductID: id, Lines: checkIngredients(&f, "lines", lines, maxRecipeLines, id, kinds)}
	if err := f.err(); err != nil {
		return Recipe{}, err
	}
	return r, nil
}
