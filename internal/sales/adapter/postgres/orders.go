package postgres

import (
	"time"

	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/sales/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/sales/app"
	"familyshop-hub/internal/sales/domain"
)

// Orders stores sales orders.
type Orders struct{ q *sqlcgen.Queries }

// NewOrders returns Orders on a transaction.
func NewOrders(tx pgx.Tx) Orders { return Orders{sqlcgen.New(tx)} }

// NextNumber implements app.OrderRepository.
func (r Orders) NextNumber(ctx context.Context, householdID, storeID uuid.UUID, day kernel.Date) (int, error) {
	n, err := r.q.NextOrderNumber(ctx, sqlcgen.NextOrderNumberParams{
		HouseholdID: householdID, StoreID: storeID, BusinessDate: pgDate(day),
	})
	return int(n), wrap("next order number", err)
}

// Insert implements app.OrderRepository.
func (r Orders) Insert(ctx context.Context, o domain.Order) error {
	s := o.State()
	if err := r.q.InsertOrder(ctx, sqlcgen.InsertOrderParams{
		ID: s.ID, HouseholdID: s.HouseholdID, StoreID: s.StoreID, Number: s.Number, BusinessDate: pgDate(s.BusinessDate),
		Subtotal: int64(s.Subtotal), DiscountType: discountCode[s.Discount.Type], DiscountValue: s.Discount.Value,
		DiscountAmount: int64(s.DiscountAmount), Total: int64(s.Total), Note: s.Note, RequestHash: s.RequestHash,
		CreatedBy: s.CreatedBy, CreatedAt: s.CreatedAt,
	}); err != nil {
		return wrap("insert sales order", err)
	}
	lines := sqlcgen.InsertOrderLinesParams{HouseholdID: s.HouseholdID, StoreID: s.StoreID, OrderID: s.ID}
	for _, l := range s.Lines {
		lines.LineNos = append(lines.LineNos, int32(l.LineNo)) //nolint:gosec // at most 200 lines
		lines.ProductIds = append(lines.ProductIds, l.ProductID)
		lines.ProductNames = append(lines.ProductNames, l.ProductName)
		lines.Units = append(lines.Units, l.Unit)
		lines.Quantities = append(lines.Quantities, int64(l.Quantity))
		lines.UnitPrices = append(lines.UnitPrices, int64(l.UnitPrice))
		lines.LineTotals = append(lines.LineTotals, int64(l.LineTotal))
		lines.UnitCosts = append(lines.UnitCosts, int64(l.UnitCost))
		lines.CostMissing = append(lines.CostMissing, l.CostMissing)
	}
	if err := r.q.InsertOrderLines(ctx, lines); err != nil {
		return wrap("insert sales order lines", err)
	}
	pays := sqlcgen.InsertPaymentsParams{HouseholdID: s.HouseholdID, StoreID: s.StoreID, OrderID: s.ID}
	for _, p := range s.Payments {
		account, tendered := uuid.Nil, int64(-1) // "none", see the query
		if p.AccountID != nil {
			account = *p.AccountID
		}
		if p.Tendered != nil {
			tendered = int64(*p.Tendered)
		}
		pays.PaymentNos = append(pays.PaymentNos, int32(p.PaymentNo)) //nolint:gosec // at most 10 payments
		pays.Methods = append(pays.Methods, paymentCode[p.Method])
		pays.AccountIds = append(pays.AccountIds, account)
		pays.Amounts = append(pays.Amounts, int64(p.Amount))
		pays.Tendered = append(pays.Tendered, tendered)
	}
	return wrap("insert sales payments", r.q.InsertPayments(ctx, pays))
}

// Get implements app.OrderRepository.
func (r Orders) Get(ctx context.Context, householdID, storeID, id uuid.UUID) (app.OrderView, error) {
	row, err := r.q.GetOrder(ctx, sqlcgen.GetOrderParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return app.OrderView{}, wrap("get sales order", err)
	}
	state, err := toState(orderHeader{
		ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, Number: row.Number, BusinessDate: row.BusinessDate,
		Status: row.Status, Subtotal: row.Subtotal, DiscountType: row.DiscountType, DiscountValue: row.DiscountValue,
		DiscountAmount: row.DiscountAmount, Total: row.Total, Note: row.Note, RequestHash: row.RequestHash,
		CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, CompletedBy: row.CompletedBy, CompletedAt: row.CompletedAt,
		CancelledAt: row.CancelledAt, ReversalID: row.ReversalID,
	})
	if err != nil {
		return app.OrderView{}, err
	}
	view := app.OrderView{OrderState: state, SellerName: row.SellerName}
	if row.ReversalID != nil {
		view.Reversal = &app.ReversalView{Reason: value(row.CancelReason), CancelledByName: value(row.CancelledByName)}
		if row.ReversalTotal != nil {
			view.Reversal.Total = kernel.Money(*row.ReversalTotal)
		}
	}

	lines, err := r.q.ListOrderLines(ctx, sqlcgen.ListOrderLinesParams{HouseholdID: householdID, StoreID: storeID, OrderID: id})
	if err != nil {
		return app.OrderView{}, wrap("list sales order lines", err)
	}
	for _, l := range lines {
		view.Lines = append(view.Lines, domain.Line{
			LineNo: int(l.LineNo), ProductID: l.ProductID, ProductName: l.ProductName, Unit: l.Unit,
			Quantity: kernel.Quantity(l.Quantity), UnitPrice: kernel.Money(l.UnitPrice), LineTotal: kernel.Money(l.LineTotal),
			UnitCost: kernel.Money(l.UnitCost), CostMissing: l.CostMissing,
		})
	}

	pays, err := r.q.ListPayments(ctx, sqlcgen.ListPaymentsParams{HouseholdID: householdID, StoreID: storeID, OrderID: id})
	if err != nil {
		return app.OrderView{}, wrap("list sales payments", err)
	}
	for _, p := range pays {
		method, err := decode(paymentCode, p.Method)
		if err != nil {
			return app.OrderView{}, err
		}
		pay := domain.Payment{PaymentNo: int(p.PaymentNo), Method: method, AccountID: p.AccountID, Amount: kernel.Money(p.Amount)}
		if p.Tendered != nil {
			t := kernel.Money(*p.Tendered)
			pay.Tendered = &t
		}
		view.Payments = append(view.Payments, pay)
		view.Accounts = append(view.Accounts, app.AccountLabel{Name: p.AccountName, Last4: p.AccountLast4})
	}
	return view, nil
}

// orderHeader has the stored columns of an order, whichever query read them.
type orderHeader struct {
	ID, HouseholdID, StoreID             uuid.UUID
	Number                               string
	BusinessDate                         time.Time
	Status                               string
	Subtotal                             int64
	DiscountType                         string
	DiscountValue, DiscountAmount, Total int64
	Note                                 string
	RequestHash                          []byte
	CreatedBy                            uuid.UUID
	CreatedAt                            time.Time
	CompletedBy                          *uuid.UUID
	CompletedAt, CancelledAt             *time.Time
	ReversalID                           *uuid.UUID
}

func toState(h orderHeader) (domain.OrderState, error) {
	status, err := decode(statusCode, h.Status)
	if err != nil {
		return domain.OrderState{}, err
	}
	discount, err := decode(discountCode, h.DiscountType)
	if err != nil {
		return domain.OrderState{}, err
	}
	return domain.OrderState{
		ID: h.ID, HouseholdID: h.HouseholdID, StoreID: h.StoreID, Number: h.Number,
		BusinessDate: kernel.DateOf(h.BusinessDate), Status: status, Subtotal: kernel.Money(h.Subtotal),
		Discount: domain.DiscountInput{Type: discount, Value: h.DiscountValue}, DiscountAmount: kernel.Money(h.DiscountAmount),
		Total: kernel.Money(h.Total), Note: h.Note, RequestHash: h.RequestHash, CreatedBy: h.CreatedBy, CreatedAt: h.CreatedAt,
		CompletedBy: h.CompletedBy, CompletedAt: h.CompletedAt, CancelledAt: h.CancelledAt, ReversalID: h.ReversalID,
	}, nil
}
