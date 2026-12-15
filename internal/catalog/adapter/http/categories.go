package http

import (
	"context"

	"familyshop-hub/internal/catalog/app"
	"familyshop-hub/internal/platform/httpapi"
)

func toCategory(c app.Category) httpapi.Category {
	return httpapi.Category{Id: c.ID, Name: c.Name, SortOrder: c.SortOrder}
}

func toCategories(cs []app.Category) []httpapi.Category {
	out := make([]httpapi.Category, 0, len(cs))
	for _, c := range cs {
		out = append(out, toCategory(c))
	}
	return out
}

// ListCategories implements UC-09.
func (h *Handler) ListCategories(ctx context.Context, _ httpapi.ListCategoriesRequestObject) (httpapi.ListCategoriesResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	cs, err := h.svc.Categories(ctx, sc)
	if err != nil {
		return nil, err
	}
	return httpapi.ListCategories200JSONResponse(toCategories(cs)), nil
}

// CreateCategory implements UC-09.
func (h *Handler) CreateCategory(ctx context.Context, req httpapi.CreateCategoryRequestObject) (httpapi.CreateCategoryResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	c, err := h.svc.CreateCategory(ctx, sc, req.Body.Name)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateCategory201JSONResponse(toCategory(c)), nil
}

// RenameCategory implements UC-09.
func (h *Handler) RenameCategory(ctx context.Context, req httpapi.RenameCategoryRequestObject) (httpapi.RenameCategoryResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	c, err := h.svc.RenameCategory(ctx, sc, req.CategoryId, req.Body.Name)
	if err != nil {
		return nil, err
	}
	return httpapi.RenameCategory200JSONResponse(toCategory(c)), nil
}

// DeleteCategory implements UC-09.
func (h *Handler) DeleteCategory(ctx context.Context, req httpapi.DeleteCategoryRequestObject) (httpapi.DeleteCategoryResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteCategory(ctx, sc, req.CategoryId); err != nil {
		return nil, err
	}
	return httpapi.DeleteCategory204Response{}, nil
}

// ReorderCategories implements UC-09.
func (h *Handler) ReorderCategories(ctx context.Context, req httpapi.ReorderCategoriesRequestObject) (httpapi.ReorderCategoriesResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	cs, err := h.svc.ReorderCategories(ctx, sc, req.Body.Ids)
	if err != nil {
		return nil, err
	}
	return httpapi.ReorderCategories200JSONResponse(toCategories(cs)), nil
}
