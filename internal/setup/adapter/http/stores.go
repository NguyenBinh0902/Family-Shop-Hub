package http

import (
	"context"

	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/setup/app"
	"familyshop-hub/internal/setup/domain"
)

var storeStatus = map[domain.StoreStatus]httpapi.StoreStatus{
	domain.StoreStatusActive: httpapi.StoreStatusACTIVE, domain.StoreStatusSuspended: httpapi.StoreStatusSUSPENDED, domain.StoreStatusClosed: httpapi.StoreStatusCLOSED,
}

func toStore(v app.StoreView) httpapi.Store {
	st := v.Store
	out := httpapi.Store{
		Id: st.ID, HouseholdId: st.HouseholdID, Name: st.Info.Name, Address: st.Info.Address,
		Color: httpapi.StoreColor(st.Info.Color), Status: storeStatus[st.Status],
		BusinessEntityId: st.BusinessEntityID, AllowNegativeStock: st.AllowNegativeStock,
		StaffDiscountCapPercent: st.StaffDiscountCap, CostingMethod: httpapi.StoreCostingMethod(st.CostingMethod),
		HasTransactions: st.HasTransactions, Role: httpapi.Role(v.Role.String()), Capabilities: []string{},
	}
	out.StoreType.Code, out.StoreType.Version, out.StoreType.Name, out.StoreType.Icon = v.Type.Code, v.Type.Version, v.Type.Name, v.Type.Icon
	if p := st.Info.Phone.String(); p != "" {
		out.Phone = &p
	}
	for _, c := range v.Type.Capabilities.All() {
		out.Capabilities = append(out.Capabilities, string(c))
	}
	return out
}

// ListStoreTypes implements UC-06.
func (h *Handler) ListStoreTypes(context.Context, httpapi.ListStoreTypesRequestObject) (httpapi.ListStoreTypesResponseObject, error) {
	out := httpapi.ListStoreTypes200JSONResponse{}
	for _, t := range h.svc.StoreTypes() {
		dto := httpapi.StoreType{
			Code: t.Code, Version: t.Version, Name: t.Name, Description: t.Description,
			Group: httpapi.StoreTypeGroup(t.Group), Icon: t.Icon, Capabilities: []httpapi.Capability{},
		}
		for _, c := range t.Capabilities.All() {
			dto.Capabilities = append(dto.Capabilities, httpapi.Capability{Code: string(c), Name: c.Name(), Description: c.Description()})
		}
		out = append(out, dto)
	}
	return out, nil
}

// CreateStore implements UC-06.
func (h *Handler) CreateStore(ctx context.Context, req httpapi.CreateStoreRequestObject) (httpapi.CreateStoreResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := app.CreateStoreInput{TypeCode: b.StoreTypeCode, BusinessEntityID: b.BusinessEntityId, Name: b.Name, Color: string(b.Color)}
	if b.Address != nil {
		in.Address = *b.Address
	}
	if b.Phone != nil {
		in.Phone = *b.Phone
	}
	v, err := h.svc.CreateStore(ctx, sc, in)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateStore201JSONResponse(toStore(v)), nil
}

// GetStore returns the store of the URL.
func (h *Handler) GetStore(ctx context.Context, _ httpapi.GetStoreRequestObject) (httpapi.GetStoreResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.Store(ctx, sc)
	if err != nil {
		return nil, err
	}
	return httpapi.GetStore200JSONResponse(toStore(v)), nil
}

// UpdateStore implements UC-08.
func (h *Handler) UpdateStore(ctx context.Context, req httpapi.UpdateStoreRequestObject) (httpapi.UpdateStoreResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	p := app.StorePatch{
		Name: b.Name, Address: b.Address, Phone: b.Phone, BusinessEntityID: b.BusinessEntityId,
		AllowNegativeStock: b.AllowNegativeStock, StaffDiscountCap: b.StaffDiscountCapPercent,
	}
	if b.Color != nil {
		c := string(*b.Color)
		p.Color = &c
	}
	v, err := h.svc.UpdateStore(ctx, sc, p)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateStore200JSONResponse(toStore(v)), nil
}

// SuspendStore implements UC-08.
func (h *Handler) SuspendStore(ctx context.Context, _ httpapi.SuspendStoreRequestObject) (httpapi.SuspendStoreResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.SuspendStore(ctx, sc)
	if err != nil {
		return nil, err
	}
	return httpapi.SuspendStore200JSONResponse(toStore(v)), nil
}

// ResumeStore implements UC-08.
func (h *Handler) ResumeStore(ctx context.Context, _ httpapi.ResumeStoreRequestObject) (httpapi.ResumeStoreResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.ResumeStore(ctx, sc)
	if err != nil {
		return nil, err
	}
	return httpapi.ResumeStore200JSONResponse(toStore(v)), nil
}

// CloseStore implements UC-08 and BR-05.
func (h *Handler) CloseStore(ctx context.Context, req httpapi.CloseStoreRequestObject) (httpapi.CloseStoreResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.CloseStore(ctx, sc, req.Body.ConfirmName)
	if err != nil {
		return nil, err
	}
	return httpapi.CloseStore200JSONResponse(toStore(v)), nil
}
