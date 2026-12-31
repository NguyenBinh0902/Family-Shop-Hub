package http

import (
	"context"

	"familyshop-hub/internal/catalog/app"
	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/platform/httpapi"
)

func toOptionGroup(v app.OptionGroupView) httpapi.OptionGroup {
	g := httpapi.OptionGroup{
		Id: v.ID, Name: v.Name, Selection: httpapi.SINGLE, Required: v.Required, MaxSelect: v.MaxSelect,
		SortOrder: v.SortOrder, Status: settingStatus(v.Status), Options: make([]httpapi.Option, 0, len(v.Options)),
	}
	if v.Selection == domain.SelectionMulti {
		g.Selection = httpapi.MULTI
	}
	for _, o := range v.Options {
		out := httpapi.Option{Id: o.ID, Name: o.Name, PriceDelta: int64(o.PriceDelta), Status: settingStatus(o.Status),
			Ingredients: make([]httpapi.OptionIngredient, 0, len(o.Ingredients))}
		for _, i := range o.Ingredients {
			p := v.Ingredients[i.ProductID]
			out.Ingredients = append(out.Ingredients, httpapi.OptionIngredient{
				ProductId: i.ProductID, ProductName: p.Info.Name, Unit: p.Info.Unit, Quantity: i.Quantity.String(),
			})
		}
		g.Options = append(g.Options, out)
	}
	return g
}

func settingStatus(s domain.SettingStatus) httpapi.SettingStatus {
	if s == domain.SettingArchived {
		return httpapi.SettingStatusARCHIVED
	}
	return httpapi.SettingStatusACTIVE
}

func toOptionGroups(vs []app.OptionGroupView) []httpapi.OptionGroup {
	out := make([]httpapi.OptionGroup, 0, len(vs))
	for _, v := range vs {
		out = append(out, toOptionGroup(v))
	}
	return out
}

// optionGroupInput reads the form. An unknown selection stays
// SelectionUnknown, which the domain refuses on its field.
func optionGroupInput(b httpapi.OptionGroupInput) domain.OptionGroupInput {
	in := domain.OptionGroupInput{Name: b.Name, Required: b.Required, MaxSelect: b.MaxSelect}
	switch b.Selection {
	case httpapi.SINGLE:
		in.Selection = domain.SelectionSingle
	case httpapi.MULTI:
		in.Selection = domain.SelectionMulti
	}
	for _, o := range b.Options {
		oi := domain.OptionInput{ID: o.Id, Name: o.Name, PriceDelta: o.PriceDelta}
		if o.Ingredients != nil {
			for _, i := range *o.Ingredients {
				oi.Ingredients = append(oi.Ingredients, domain.IngredientInput{ProductID: i.ProductId, Quantity: i.Quantity})
			}
		}
		in.Options = append(in.Options, oi)
	}
	return in
}

// ListOptionGroups implements UC-10.
func (h *Handler) ListOptionGroups(ctx context.Context, req httpapi.ListOptionGroupsRequestObject) (httpapi.ListOptionGroupsResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	gs, err := h.svc.OptionGroups(ctx, sc, req.Params.IncludeArchived != nil && *req.Params.IncludeArchived)
	if err != nil {
		return nil, err
	}
	return httpapi.ListOptionGroups200JSONResponse(toOptionGroups(gs)), nil
}

// CreateOptionGroup implements UC-10.
func (h *Handler) CreateOptionGroup(ctx context.Context, req httpapi.CreateOptionGroupRequestObject) (httpapi.CreateOptionGroupResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	g, err := h.svc.CreateOptionGroup(ctx, sc, optionGroupInput(*req.Body))
	if err != nil {
		return nil, err
	}
	return httpapi.CreateOptionGroup201JSONResponse(toOptionGroup(g)), nil
}

// UpdateOptionGroup implements UC-10 (M7 plan Q5).
func (h *Handler) UpdateOptionGroup(ctx context.Context, req httpapi.UpdateOptionGroupRequestObject) (httpapi.UpdateOptionGroupResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	g, err := h.svc.UpdateOptionGroup(ctx, sc, req.GroupId, optionGroupInput(*req.Body))
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateOptionGroup200JSONResponse(toOptionGroup(g)), nil
}

// DeleteOptionGroup implements UC-10 (M7 plan Q5).
func (h *Handler) DeleteOptionGroup(ctx context.Context, req httpapi.DeleteOptionGroupRequestObject) (httpapi.DeleteOptionGroupResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteOptionGroup(ctx, sc, req.GroupId); err != nil {
		return nil, err
	}
	return httpapi.DeleteOptionGroup204Response{}, nil
}

// ReorderOptionGroups implements UC-10.
func (h *Handler) ReorderOptionGroups(ctx context.Context, req httpapi.ReorderOptionGroupsRequestObject) (httpapi.ReorderOptionGroupsResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	gs, err := h.svc.ReorderOptionGroups(ctx, sc, req.Body.Ids)
	if err != nil {
		return nil, err
	}
	return httpapi.ReorderOptionGroups200JSONResponse(toOptionGroups(gs)), nil
}

// GetProductOptionGroups implements UC-10.
func (h *Handler) GetProductOptionGroups(ctx context.Context, req httpapi.GetProductOptionGroupsRequestObject) (httpapi.GetProductOptionGroupsResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := h.svc.ProductOptionGroups(ctx, sc, req.ProductId)
	if err != nil {
		return nil, err
	}
	return httpapi.GetProductOptionGroups200JSONResponse{GroupIds: ids}, nil
}

// SetProductOptionGroups implements UC-10.
func (h *Handler) SetProductOptionGroups(ctx context.Context, req httpapi.SetProductOptionGroupsRequestObject) (httpapi.SetProductOptionGroupsResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := h.svc.SetProductOptionGroups(ctx, sc, req.ProductId, req.Body.GroupIds)
	if err != nil {
		return nil, err
	}
	return httpapi.SetProductOptionGroups200JSONResponse{GroupIds: ids}, nil
}
