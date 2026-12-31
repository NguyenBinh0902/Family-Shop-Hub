package http

import (
	"context"
	"fmt"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/sales/app"
	"familyshop-hub/internal/sales/domain"
)

func toOrderInput(b httpapi.OrderInput) (domain.OrderInput, error) {
	in := domain.OrderInput{CustomerID: b.CustomerId, Note: text(b.Note)}
	if b.Discount != nil {
		t, err := parseEnum(discountCode, b.Discount.Type, "discount.type")
		if err != nil {
			return domain.OrderInput{}, err
		}
		in.Discount = domain.DiscountInput{Type: t, Value: b.Discount.Value}
	}
	for _, l := range b.Lines {
		in.Lines = append(in.Lines, domain.LineInput{ProductID: l.ProductId, Quantity: l.Quantity, UnitPrice: l.UnitPrice,
			SerialUnitID: l.SerialUnitId, OptionIDs: deref(l.OptionIds)})
	}
	for i, p := range b.Payments {
		m, err := parseEnum(paymentCode, p.Method, fmt.Sprintf("payments[%d].method", i))
		if err != nil {
			return domain.OrderInput{}, err
		}
		in.Payments = append(in.Payments, domain.PaymentInput{Method: m, AccountID: p.AccountId, Amount: p.Amount, Tendered: p.Tendered,
			DepositID: p.DepositId})
	}
	return in, nil
}

// toOrder shows an order without its costs: the till and the invoice never
// show them.
func toOrder(v app.OrderView) httpapi.Order {
	out := httpapi.Order{
		Id: v.ID, Number: v.Number, BusinessDate: date(v.BusinessDate), Status: statusCode[v.Status],
		Subtotal: int64(v.Subtotal), Discount: httpapi.OrderDiscount{Type: discountCode[v.Discount.Type], Value: v.Discount.Value},
		DiscountAmount: int64(v.DiscountAmount), Total: int64(v.Total), Note: v.Note, CreatedBy: v.CreatedBy,
		SellerName: v.SellerName, CreatedAt: v.CreatedAt, CompletedAt: v.CompletedAt,
		Store: httpapi.OrderStore{Name: v.Store.Name, Address: v.Store.Address, Phone: v.Store.Phone},
		Lines: make([]httpapi.OrderLine, 0, len(v.Lines)), Payments: make([]httpapi.OrderPayment, 0, len(v.Payments)),
	}
	for _, l := range v.Lines {
		line := httpapi.OrderLine{
			LineNo: l.LineNo, ProductId: l.ProductID, ProductName: l.ProductName, Unit: l.Unit,
			Quantity: l.Quantity.String(), UnitPrice: int64(l.UnitPrice), LineTotal: int64(l.LineTotal),
			SerialUnitId: l.SerialUnitID,
		}
		line.Options = lineOptions(l.Options)
		if l.Serial != "" {
			s := l.Serial.String()
			line.Serial = &s
		}
		if l.WarrantyUntil != nil {
			d := date(*l.WarrantyUntil)
			line.WarrantyUntil = &d
		}
		out.Lines = append(out.Lines, line)
	}
	for i, p := range v.Payments {
		pay := httpapi.OrderPayment{Method: paymentCode[p.Method], AccountId: p.AccountID, Amount: int64(p.Amount),
			Change: int64(p.Change()), DepositId: p.DepositID}
		if p.Tendered != nil {
			t := int64(*p.Tendered)
			pay.Tendered = &t
		}
		if i < len(v.Accounts) && p.AccountID != nil {
			pay.AccountName, pay.AccountLast4 = optional(v.Accounts[i].Name), optional(v.Accounts[i].Last4)
		}
		out.Payments = append(out.Payments, pay)
	}
	if c := v.Customer; c != nil {
		out.Customer = &httpapi.OrderCustomer{Id: c.ID, Name: c.Name}
		if c.Phone != nil {
			out.Customer.Phone = optional(c.Phone.String())
		}
	}
	if v.Reversal != nil && v.CancelledAt != nil {
		out.Reversal = &httpapi.OrderReversal{Reason: v.Reversal.Reason, Total: int64(v.Reversal.Total),
			CancelledAt: *v.CancelledAt, CancelledByName: v.Reversal.CancelledByName}
	}
	return out
}

// CreateOrder implements UC-16: 201 for a new order, 200 when the same
// order was already recorded with this id (BR-17).
func (h *Handler) CreateOrder(ctx context.Context, req httpapi.CreateOrderRequestObject) (httpapi.CreateOrderResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	in, err := toOrderInput(*req.Body)
	if err != nil {
		return nil, err
	}
	view, created, err := h.svc.CreateOrder(ctx, sc, req.Body.Id, in)
	if err != nil {
		return nil, err
	}
	if created {
		return httpapi.CreateOrder201JSONResponse(toOrder(view)), nil
	}
	return httpapi.CreateOrder200JSONResponse(toOrder(view)), nil
}

// GetOrder implements the order detail of UC-16 and UC-21.
func (h *Handler) GetOrder(ctx context.Context, req httpapi.GetOrderRequestObject) (httpapi.GetOrderResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	view, err := h.svc.Order(ctx, sc, req.OrderId)
	if err != nil {
		return nil, err
	}
	return httpapi.GetOrder200JSONResponse(toOrder(view)), nil
}

// CancelOrder implements UC-20.
func (h *Handler) CancelOrder(ctx context.Context, req httpapi.CancelOrderRequestObject) (httpapi.CancelOrderResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	view, err := h.svc.CancelOrder(ctx, sc, req.OrderId, req.Body.Reason)
	if err != nil {
		return nil, err
	}
	return httpapi.CancelOrder200JSONResponse(toOrder(view)), nil
}

// ListOrders implements the order list of one business day (Q16).
func (h *Handler) ListOrders(ctx context.Context, req httpapi.ListOrdersRequestObject) (httpapi.ListOrdersResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	q := app.OrderQuery{Cursor: p.Cursor}
	if p.Limit != nil {
		q.Limit = *p.Limit
	}
	if p.Date != nil {
		day := kernel.DateOf(p.Date.Time)
		q.Day = &day
	}
	if p.Status != nil {
		st, err := parseEnum(statusCode, *p.Status, "status")
		if err != nil {
			return nil, err
		}
		q.Status = &st
	}
	page, err := h.svc.Orders(ctx, sc, q)
	if err != nil {
		return nil, err
	}
	return httpapi.ListOrders200JSONResponse(orderPage(page)), nil
}

func orderPage(page app.Page[app.OrderView]) httpapi.OrderPage {
	out := httpapi.OrderPage{Items: make([]httpapi.OrderSummary, 0, len(page.Items)), NextCursor: page.NextCursor}
	for _, v := range page.Items {
		item := httpapi.OrderSummary{
			Id: v.ID, Number: v.Number, BusinessDate: date(v.BusinessDate), Status: statusCode[v.Status], Total: int64(v.Total),
			CreatedBy: v.CreatedBy, SellerName: v.SellerName, CreatedAt: v.CreatedAt, CompletedAt: v.CompletedAt,
			CancelledAt: v.CancelledAt,
		}
		if v.Customer != nil {
			item.CustomerName = &v.Customer.Name
		}
		out.Items = append(out.Items, item)
	}
	return out
}

// ListCustomerOrders serves a customer's orders at the store (UC-23).
func (h *Handler) ListCustomerOrders(ctx context.Context, req httpapi.ListCustomerOrdersRequestObject) (httpapi.ListCustomerOrdersResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	limit := 0
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	page, err := h.svc.CustomerOrders(ctx, sc, req.CustomerId, req.Params.Cursor, limit)
	if err != nil {
		return nil, err
	}
	return httpapi.ListCustomerOrders200JSONResponse(orderPage(page)), nil
}

func lineOptions(opts []domain.LineOption) []httpapi.OrderLineOption {
	out := make([]httpapi.OrderLineOption, 0, len(opts))
	for _, o := range opts {
		out = append(out, httpapi.OrderLineOption{OptionId: o.OptionID, Group: o.Group, Name: o.Name, PriceDelta: int64(o.PriceDelta)})
	}
	return out
}
