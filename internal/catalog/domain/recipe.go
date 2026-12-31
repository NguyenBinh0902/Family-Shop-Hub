package domain

import (
	"math"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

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

// Cost estimates what a serving costs from the average cost of each
// ingredient by id (BR-10): each ingredient's amount times its cost,
// rounded to the đồng (BR-33), summed. An ingredient without a cost makes
// the estimate missing (BR-28).
func (r Recipe) Cost(costs map[uuid.UUID]kernel.Money) (cost kernel.Money, missing bool, err error) {
	for _, l := range r.Lines {
		c, ok := costs[l.ProductID]
		if !ok {
			return 0, true, nil
		}
		v, err := kernel.MulDivRound(int64(l.Quantity), int64(c), kernel.QuantityScale)
		if err == nil && v > math.MaxInt64-int64(cost) { // costs are never negative
			err = kernel.ErrOverflow
		}
		if err != nil {
			return 0, false, err
		}
		cost += kernel.Money(v)
	}
	return cost, false, nil
}
