package http

import (
	"context"

	"familyshop-hub/internal/catalog/app"
	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/platform/httpapi"
)

func toRecipe(v app.RecipeView) httpapi.Recipe {
	out := httpapi.Recipe{Lines: make([]httpapi.RecipeLine, 0, len(v.Lines))}
	for _, l := range v.Lines {
		p := v.Ingredients[l.ProductID]
		line := httpapi.RecipeLine{ProductId: l.ProductID, ProductName: p.Info.Name, Unit: p.Info.Unit, Quantity: l.Quantity.String()}
		if c, ok := v.UnitCosts[l.ProductID]; ok {
			cost := int64(c)
			line.UnitCost = &cost
		}
		out.Lines = append(out.Lines, line)
	}
	if v.Cost != nil {
		cost := int64(*v.Cost)
		out.EstimatedCost = &cost
	}
	return out
}

// GetRecipe implements UC-11.
func (h *Handler) GetRecipe(ctx context.Context, req httpapi.GetRecipeRequestObject) (httpapi.GetRecipeResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.Recipe(ctx, sc, req.ProductId)
	if err != nil {
		return nil, err
	}
	return httpapi.GetRecipe200JSONResponse(toRecipe(v)), nil
}

// SetRecipe implements UC-11 (M7 plan Q7).
func (h *Handler) SetRecipe(ctx context.Context, req httpapi.SetRecipeRequestObject) (httpapi.SetRecipeResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	lines := make([]domain.IngredientInput, 0, len(req.Body.Lines))
	for _, l := range req.Body.Lines {
		lines = append(lines, domain.IngredientInput{ProductID: l.ProductId, Quantity: l.Quantity})
	}
	v, err := h.svc.SetRecipe(ctx, sc, req.ProductId, lines)
	if err != nil {
		return nil, err
	}
	return httpapi.SetRecipe200JSONResponse(toRecipe(v)), nil
}
