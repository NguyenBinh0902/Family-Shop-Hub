package http

import (
	"context"

	"familyshop-hub/internal/customer/app"
	"familyshop-hub/internal/customer/domain"
	"familyshop-hub/internal/platform/httpapi"
)

var methodCode = map[domain.Method]httpapi.CollectionMethod{
	domain.MethodCash: httpapi.CollectionMethodCASH, domain.MethodBankTransfer: httpapi.CollectionMethodBANKTRANSFER,
	domain.MethodEWallet: httpapi.CollectionMethodEWALLET,
}

// method returns the method a code names; an unknown code is MethodUnknown,
// which the form check reports on the field.
func method(code httpapi.CollectionMethod) domain.Method {
	for m, c := range methodCode {
		if c == code {
			return m
		}
	}
	return domain.MethodUnknown
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// toCollection shows a collection as its receipt prints it (M5 plan Q3).
func toCollection(v app.CollectionView) httpapi.DebtCollection {
	out := httpapi.DebtCollection{
		Id: v.ID, Customer: httpapi.OrderCustomer{Id: v.Customer.ID, Name: v.Customer.Name}, Amount: int64(v.Amount),
		Method: methodCode[v.Method], AccountId: v.AccountID, Note: v.Note, DebtAfter: int64(v.DebtAfter),
		CollectorName: v.CollectorName, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt,
		Store:       httpapi.OrderStore{Name: v.Store.Name, Address: v.Store.Address, Phone: v.Store.Phone},
		Allocations: make([]httpapi.DebtAllocation, 0, len(v.Allocations)),
	}
	if v.Customer.Phone != nil {
		out.Customer.Phone = optional(v.Customer.Phone.String())
	}
	if v.AccountID != nil {
		out.AccountName, out.AccountLast4 = optional(v.Account.Name), optional(v.Account.Last4)
	}
	for _, a := range v.Allocations {
		out.Allocations = append(out.Allocations, httpapi.DebtAllocation{
			OrderId: a.OrderID, OrderNumber: a.OrderNumber, Amount: int64(a.Amount),
		})
	}
	return out
}

// CollectDebt implements UC-24: 201 for a new collection, 200 when the same
// one was already recorded with this id (BR-17).
func (h *Handler) CollectDebt(ctx context.Context, req httpapi.CollectDebtRequestObject) (httpapi.CollectDebtResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	v, created, err := h.svc.CollectDebt(ctx, sc, b.Id, domain.CollectionInput{
		CustomerID: b.CustomerId, Amount: b.Amount, Method: method(b.Method), AccountID: b.AccountId, Note: deref(b.Note),
	})
	if err != nil {
		return nil, err
	}
	if created {
		return httpapi.CollectDebt201JSONResponse(toCollection(v)), nil
	}
	return httpapi.CollectDebt200JSONResponse(toCollection(v)), nil
}

// GetDebtCollection serves a receipt to print again (M5 plan Q3).
func (h *Handler) GetDebtCollection(ctx context.Context, req httpapi.GetDebtCollectionRequestObject) (httpapi.GetDebtCollectionResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.Collection(ctx, sc, req.CollectionId)
	if err != nil {
		return nil, err
	}
	return httpapi.GetDebtCollection200JSONResponse(toCollection(v)), nil
}
