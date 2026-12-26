// Package http adapts the customer use cases to the generated API.
package http

import (
	"context"

	"familyshop-hub/internal/customer/app"
	"familyshop-hub/internal/customer/domain"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/tenant"
)

// Handler serves the customer endpoints.
type Handler struct{ svc *app.Service }

// NewHandler returns a Handler.
func NewHandler(svc *app.Service) *Handler { return &Handler{svc} }

type wiringError string

func (e wiringError) Error() string { return string(e) }

func scope(ctx context.Context) (tenant.Scope, error) {
	s, ok := tenant.ScopeFrom(ctx)
	if !ok {
		return tenant.Scope{}, wiringError("customer http: route without tenant scope")
	}
	return s, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func toCustomer(c domain.Customer) httpapi.Customer {
	out := httpapi.Customer{Id: c.ID, Name: c.Name, Note: c.Note, CreatedAt: c.CreatedAt}
	if c.Phone != nil {
		p := c.Phone.String()
		out.Phone = &p
	}
	return out
}

func toDetails(in httpapi.CustomerInput) domain.DetailsInput {
	return domain.DetailsInput{Name: in.Name, Phone: deref(in.Phone), Note: deref(in.Note)}
}

func toReceivable(r domain.Receivable) httpapi.Receivable {
	return httpapi.Receivable{
		Id: r.ID, OrderId: r.OrderID, OrderNumber: r.OrderNumber, Original: int64(r.Original),
		Remaining: int64(r.Remaining), CreatedAt: r.CreatedAt,
	}
}

// ListCustomers implements the search of UC-22.
func (h *Handler) ListCustomers(ctx context.Context, req httpapi.ListCustomersRequestObject) (httpapi.ListCustomersResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	q := app.SearchQuery{Text: deref(p.Q), Cursor: p.Cursor}
	if p.Owing != nil {
		q.Owing = *p.Owing
	}
	if p.Limit != nil {
		q.Limit = *p.Limit
	}
	page, err := h.svc.Customers(ctx, sc, q)
	if err != nil {
		return nil, err
	}
	out := httpapi.ListCustomers200JSONResponse{Items: make([]httpapi.CustomerHit, 0, len(page.Items)), NextCursor: page.NextCursor}
	for _, c := range page.Items {
		hit := httpapi.CustomerHit{Id: c.ID, Name: c.Name, Debt: int64(c.Debt)}
		if c.Phone != nil {
			p := c.Phone.String()
			hit.Phone = &p
		}
		out.Items = append(out.Items, hit)
	}
	return out, nil
}

// CreateCustomer implements UC-22: 201 for a new customer, 200 for the one
// who already has the phone (BR-20).
func (h *Handler) CreateCustomer(ctx context.Context, req httpapi.CreateCustomerRequestObject) (httpapi.CreateCustomerResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	c, existing, err := h.svc.CreateCustomer(ctx, sc, toDetails(*req.Body))
	if err != nil {
		return nil, err
	}
	out := httpapi.CustomerCreated{Customer: toCustomer(c), Existing: existing}
	if existing {
		return httpapi.CreateCustomer200JSONResponse(out), nil
	}
	return httpapi.CreateCustomer201JSONResponse(out), nil
}

// UpdateCustomer implements the edit of UC-22 (Q2).
func (h *Handler) UpdateCustomer(ctx context.Context, req httpapi.UpdateCustomerRequestObject) (httpapi.UpdateCustomerResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	c, err := h.svc.UpdateCustomer(ctx, sc, req.CustomerId, toDetails(*req.Body))
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateCustomer200JSONResponse(toCustomer(c)), nil
}

// GetCustomer implements the store part of UC-23.
func (h *Handler) GetCustomer(ctx context.Context, req httpapi.GetCustomerRequestObject) (httpapi.GetCustomerResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.Customer(ctx, sc, req.CustomerId)
	if err != nil {
		return nil, err
	}
	out := httpapi.GetCustomer200JSONResponse{
		Customer:  toCustomer(v.Customer),
		Store:     httpapi.CustomerStoreSummary{OrderCount: v.Store.OrderCount, TotalBought: int64(v.Store.Total), Debt: int64(v.Store.Debt)},
		OpenDebts: make([]httpapi.Receivable, 0, len(v.OpenDebts)),
	}
	for _, r := range v.OpenDebts {
		out.OpenDebts = append(out.OpenDebts, toReceivable(r))
	}
	return out, nil
}

// GetCustomerHouseholdSummary implements the household part of UC-23.
func (h *Handler) GetCustomerHouseholdSummary(ctx context.Context, req httpapi.GetCustomerHouseholdSummaryRequestObject) (httpapi.GetCustomerHouseholdSummaryResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	sum, err := h.svc.CustomerSummary(ctx, sc, req.CustomerId)
	if err != nil {
		return nil, err
	}
	out := httpapi.GetCustomerHouseholdSummary200JSONResponse{
		TotalBought: int64(sum.Total), Debt: int64(sum.Debt), Stores: make([]httpapi.CustomerStoreLine, 0, len(sum.Stores)),
	}
	for _, s := range sum.Stores {
		out.Stores = append(out.Stores, httpapi.CustomerStoreLine{
			StoreId: s.ID, StoreName: s.Name, Closed: s.Closed, OrderCount: s.OrderCount,
			TotalBought: int64(s.Total), Debt: int64(s.Debt),
		})
	}
	return out, nil
}

// GetDebtSummary serves the home page's "customers owing" card (Q15).
func (h *Handler) GetDebtSummary(ctx context.Context, _ httpapi.GetDebtSummaryRequestObject) (httpapi.GetDebtSummaryResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	sum, err := h.svc.DebtSummary(ctx, sc)
	if err != nil {
		return nil, err
	}
	return httpapi.GetDebtSummary200JSONResponse{CustomerCount: sum.CustomerCount, Total: int64(sum.Total)}, nil
}
