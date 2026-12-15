package http

import (
	"context"

	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/platform/httpapi"
)

func toSupplier(s domain.Supplier) httpapi.Supplier {
	return httpapi.Supplier{Id: s.ID, Name: s.Name, Phone: optional(s.Phone.String()), Address: s.Address,
		Note: s.Note, CreatedAt: s.CreatedAt}
}

// ListSuppliers implements UC-12 step 1.
func (h *Handler) ListSuppliers(ctx context.Context, req httpapi.ListSuppliersRequestObject) (httpapi.ListSuppliersResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	suppliers, err := h.svc.Suppliers(ctx, sc, text(req.Params.Q))
	if err != nil {
		return nil, err
	}
	out := make(httpapi.ListSuppliers200JSONResponse, 0, len(suppliers))
	for _, s := range suppliers {
		out = append(out, toSupplier(s))
	}
	return out, nil
}

// CreateSupplier implements UC-12 step 1 (quick create).
func (h *Handler) CreateSupplier(ctx context.Context, req httpapi.CreateSupplierRequestObject) (httpapi.CreateSupplierResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	s, err := h.svc.CreateSupplier(ctx, sc, app.SupplierInput{Name: b.Name, Phone: text(b.Phone), Address: text(b.Address), Note: text(b.Note)})
	if err != nil {
		return nil, err
	}
	return httpapi.CreateSupplier201JSONResponse(toSupplier(s)), nil
}

// ListPaymentAccounts implements UC-12 step 3 (Q23).
func (h *Handler) ListPaymentAccounts(ctx context.Context, _ httpapi.ListPaymentAccountsRequestObject) (httpapi.ListPaymentAccountsResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	accounts, err := h.svc.PaymentAccounts(ctx, sc)
	if err != nil {
		return nil, err
	}
	out := make(httpapi.ListPaymentAccounts200JSONResponse, 0, len(accounts))
	for _, a := range accounts {
		out = append(out, httpapi.PaymentAccount{Id: a.ID, Method: paymentCode[a.Method], Name: a.Name, Last4: a.Last4})
	}
	return out, nil
}
