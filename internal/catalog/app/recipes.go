package app

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// RecipeView is a recipe with its ingredients' names and units and, for
// those who may see costs, what a serving is estimated to cost (UC-11).
type RecipeView struct {
	domain.Recipe
	Ingredients map[uuid.UUID]domain.ProductState
	// UnitCosts holds each ingredient's average cost; nil without
	// cost.view, and an ingredient without a cost is absent (BR-28).
	UnitCosts map[uuid.UUID]kernel.Money
	// Cost is nil without cost.view or when an ingredient has no cost.
	Cost *kernel.Money
}

// recipeStore loads the store and refuses one without recipes.
func recipeStore(ctx context.Context, r Repos, scope tenant.Scope) (Store, error) {
	st, err := r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return Store{}, err
	}
	if !st.Rules.Recipes {
		return Store{}, domain.ErrNoRecipes
	}
	return st, nil
}

// Recipe returns a product's recipe, with no lines when it has none
// (UC-11). Managers keep recipes; staff do not see them.
func (s *Service) Recipe(ctx context.Context, scope tenant.Scope, productID uuid.UUID) (RecipeView, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return RecipeView{}, err
	}
	var out RecipeView
	err := s.inStore(ctx, scope, func(ctx context.Context, r Repos) error {
		if _, err := recipeStore(ctx, r, scope); err != nil {
			return err
		}
		if _, err := r.Products.Get(ctx, scope.HouseholdID, scope.StoreID, productID); err != nil {
			return notFound(err, domain.ErrProductNotFound)
		}
		lines, err := r.Recipes.Lines(ctx, scope.HouseholdID, scope.StoreID, []uuid.UUID{productID})
		if err != nil {
			return err
		}
		out, err = recipeView(ctx, r, scope, domain.Recipe{ProductID: productID, Lines: lines[productID]})
		return err
	})
	return out, err
}

// SetRecipe replaces a product's recipe (UC-11, M7 plan Q7); no lines
// removes it. Orders already made keep what they took (BR-16); the change is
// logged with the recipe before and after.
func (s *Service) SetRecipe(ctx context.Context, scope tenant.Scope, productID uuid.UUID, lines []domain.IngredientInput) (RecipeView, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return RecipeView{}, err
	}
	var out RecipeView
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		st, err := recipeStore(ctx, r, scope)
		if err != nil {
			return err
		}
		if st.ReadOnly != nil {
			return st.ReadOnly
		}
		p, err := r.Products.GetForUpdate(ctx, scope.HouseholdID, scope.StoreID, productID)
		if err != nil {
			return notFound(err, domain.ErrProductNotFound)
		}
		ids := make([]uuid.UUID, 0, len(lines))
		for _, l := range lines {
			ids = append(ids, l.ProductID)
		}
		kinds, err := kindsOf(ctx, r, scope, ids)
		if err != nil {
			return err
		}
		rec, err := domain.NewRecipe(productID, p.State().StockTracking, lines, kinds)
		if err != nil {
			return err
		}
		before, err := r.Recipes.Lines(ctx, scope.HouseholdID, scope.StoreID, []uuid.UUID{productID})
		if err != nil {
			return err
		}
		if err := r.Recipes.Replace(ctx, scope.HouseholdID, scope.StoreID, rec); err != nil {
			return err
		}
		if err := r.Audit.Record(ctx, audit.Entry{
			HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, ActorID: scope.UserID,
			Action: "product.recipe_changed", TargetType: "product", TargetID: productID,
			Before: map[string]any{"lines": auditLines(before[productID])},
			After:  map[string]any{"lines": auditLines(rec.Lines)},
		}); err != nil {
			return err
		}
		out, err = recipeView(ctx, r, scope, rec)
		return err
	})
	return out, err
}

func auditLines(lines []domain.Ingredient) []map[string]any {
	out := make([]map[string]any, 0, len(lines))
	for _, l := range lines {
		out = append(out, map[string]any{"productId": l.ProductID, "quantity": l.Quantity.String()})
	}
	return out
}

// kindsOf returns the stock tracking of the store's products among ids.
func kindsOf(ctx context.Context, r Repos, scope tenant.Scope, ids []uuid.UUID) (domain.IngredientKinds, error) {
	kinds := domain.IngredientKinds{}
	if len(ids) == 0 {
		return kinds, nil
	}
	products, err := r.Products.GetMany(ctx, scope.HouseholdID, scope.StoreID, ids)
	for _, p := range products {
		kinds[p.State().ID] = p.State().StockTracking
	}
	return kinds, err
}

// recipeView names the ingredients and, with cost.view, prices a serving.
func recipeView(ctx context.Context, r Repos, scope tenant.Scope, rec domain.Recipe) (RecipeView, error) {
	v := RecipeView{Recipe: rec, Ingredients: map[uuid.UUID]domain.ProductState{}}
	if len(rec.Lines) == 0 {
		return v, nil
	}
	ids := make([]uuid.UUID, 0, len(rec.Lines))
	for _, l := range rec.Lines {
		ids = append(ids, l.ProductID)
	}
	products, err := r.Products.GetMany(ctx, scope.HouseholdID, scope.StoreID, ids)
	if err != nil {
		return RecipeView{}, err
	}
	for _, p := range products {
		v.Ingredients[p.State().ID] = p.State()
	}
	if !permission.Can(scope, permission.CostView) {
		return v, nil
	}
	if v.UnitCosts, err = r.Costs.AverageCosts(ctx, scope, ids); err != nil {
		return RecipeView{}, err
	}
	cost, missing, err := rec.Cost(v.UnitCosts)
	if err != nil {
		return RecipeView{}, err
	}
	if !missing {
		v.Cost = &cost
	}
	return v, nil
}
