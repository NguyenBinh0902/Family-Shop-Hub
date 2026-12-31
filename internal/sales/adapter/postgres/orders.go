package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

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
	header := sqlcgen.InsertOrderParams{
		ID: s.ID, HouseholdID: s.HouseholdID, StoreID: s.StoreID, Number: s.Number, BusinessDate: pgDate(s.BusinessDate),
		Subtotal: int64(s.Subtotal), DiscountType: discountCode[s.Discount.Type], DiscountValue: s.Discount.Value,
		DiscountAmount: int64(s.DiscountAmount), Total: int64(s.Total), Note: s.Note, RequestHash: s.RequestHash,
		CreatedBy: s.CreatedBy, CreatedAt: s.CreatedAt,
	}
	if c := s.Customer; c != nil {
		// The snapshot keeps the name and phone the customer had (Q14).
		header.CustomerID, header.CustomerName = &c.ID, &c.Name
		if c.Phone != nil {
			phone := c.Phone.String()
			header.CustomerPhone = &phone
		}
	}
	if err := r.q.InsertOrder(ctx, header); err != nil {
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
		unit, warranty := uuid.Nil, time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC) // "none", see the query
		if l.SerialUnitID != nil {
			unit = *l.SerialUnitID
		}
		if l.WarrantyUntil != nil {
			warranty = pgDate(*l.WarrantyUntil)
		}
		lines.SerialUnitIds = append(lines.SerialUnitIds, unit)
		lines.Serials = append(lines.Serials, l.Serial.String())
		lines.WarrantyUntils = append(lines.WarrantyUntils, warranty)
		options, err := lineOptions(l.Options)
		if err != nil {
			return err
		}
		lines.Options = append(lines.Options, options)
	}
	if err := r.q.InsertOrderLines(ctx, lines); err != nil {
		return wrap("insert sales order lines", err)
	}
	pays := sqlcgen.InsertPaymentsParams{HouseholdID: s.HouseholdID, StoreID: s.StoreID, OrderID: s.ID}
	for _, p := range s.Payments {
		account, tendered, deposit := uuid.Nil, int64(-1), uuid.Nil // "none", see the query
		if p.AccountID != nil {
			account = *p.AccountID
		}
		if p.DepositID != nil {
			deposit = *p.DepositID
		}
		if p.Tendered != nil {
			tendered = int64(*p.Tendered)
		}
		pays.PaymentNos = append(pays.PaymentNos, int32(p.PaymentNo)) //nolint:gosec // at most 10 payments
		pays.Methods = append(pays.Methods, paymentCode[p.Method])
		pays.AccountIds = append(pays.AccountIds, account)
		pays.Amounts = append(pays.Amounts, int64(p.Amount))
		pays.Tendered = append(pays.Tendered, tendered)
		pays.DepositIds = append(pays.DepositIds, deposit)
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
		CustomerID: row.CustomerID, CustomerName: row.CustomerName, CustomerPhone: row.CustomerPhone,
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

	if view.Lines, err = r.lines(ctx, householdID, storeID, id); err != nil {
		return app.OrderView{}, err
	}

	if view.Payments, view.Accounts, err = r.payments(ctx, householdID, storeID, id); err != nil {
		return app.OrderView{}, err
	}
	return view, nil
}

// payments reads an order's payments with the names of their accounts.
func (r Orders) payments(ctx context.Context, householdID, storeID, id uuid.UUID) ([]domain.Payment, []app.AccountLabel, error) {
	rows, err := r.q.ListPayments(ctx, sqlcgen.ListPaymentsParams{HouseholdID: householdID, StoreID: storeID, OrderID: id})
	if err != nil {
		return nil, nil, wrap("list sales payments", err)
	}
	pays, labels := make([]domain.Payment, 0, len(rows)), make([]app.AccountLabel, 0, len(rows))
	for _, p := range rows {
		method, err := decode(paymentCode, p.Method)
		if err != nil {
			return nil, nil, err
		}
		pay := domain.Payment{PaymentNo: int(p.PaymentNo), Method: method, AccountID: p.AccountID, Amount: kernel.Money(p.Amount),
			DepositID: p.DepositID}
		if p.Tendered != nil {
			t := kernel.Money(*p.Tendered)
			pay.Tendered = &t
		}
		pays = append(pays, pay)
		labels = append(labels, app.AccountLabel{Name: p.AccountName, Last4: p.AccountLast4})
	}
	return pays, labels, nil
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
	CustomerID                           *uuid.UUID
	CustomerName, CustomerPhone          *string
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
	var customer *domain.Customer
	if h.CustomerID != nil {
		customer = &domain.Customer{ID: *h.CustomerID, Name: value(h.CustomerName)}
		if h.CustomerPhone != nil {
			phone := kernel.Phone(*h.CustomerPhone)
			customer.Phone = &phone
		}
	}
	return domain.OrderState{
		ID: h.ID, Customer: customer, HouseholdID: h.HouseholdID, StoreID: h.StoreID, Number: h.Number,
		BusinessDate: kernel.DateOf(h.BusinessDate), Status: status, Subtotal: kernel.Money(h.Subtotal),
		Discount: domain.DiscountInput{Type: discount, Value: h.DiscountValue}, DiscountAmount: kernel.Money(h.DiscountAmount),
		Total: kernel.Money(h.Total), Note: h.Note, RequestHash: h.RequestHash, CreatedBy: h.CreatedBy, CreatedAt: h.CreatedAt,
		CompletedBy: h.CompletedBy, CompletedAt: h.CompletedAt, CancelledAt: h.CancelledAt, ReversalID: h.ReversalID,
	}, nil
}

// GetForUpdate implements app.OrderRepository.
func (r Orders) GetForUpdate(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.Order, error) {
	row, err := r.q.GetOrderForUpdate(ctx, sqlcgen.GetOrderForUpdateParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return domain.Order{}, wrap("lock sales order", err)
	}
	state, err := toState(header(row))
	if err != nil {
		return domain.Order{}, err
	}
	// Cancelling gives back the deposits the order took off (UC-20).
	if state.Payments, _, err = r.payments(ctx, householdID, storeID, id); err != nil {
		return domain.Order{}, err
	}
	if state.Lines, err = r.lines(ctx, householdID, storeID, id); err != nil {
		return domain.Order{}, err
	}
	return domain.RestoreOrder(state), nil
}

// Cancel implements app.OrderRepository.
func (r Orders) Cancel(ctx context.Context, cancelled domain.Order, reversal domain.Reversal) error {
	o, rs := cancelled.State(), reversal.State()
	if err := r.q.InsertReversal(ctx, sqlcgen.InsertReversalParams{
		ID: rs.ID, HouseholdID: rs.HouseholdID, StoreID: rs.StoreID, OrderID: rs.OrderID, Reason: rs.Reason,
		Total: int64(rs.Total), CreatedBy: rs.CreatedBy, CreatedAt: rs.CreatedAt,
	}); err != nil {
		return wrap("insert sales reversal", err)
	}
	lines := sqlcgen.InsertReversalLinesParams{HouseholdID: rs.HouseholdID, StoreID: rs.StoreID, ReversalID: rs.ID}
	for _, l := range rs.Lines {
		lines.LineNos = append(lines.LineNos, int32(l.LineNo)) //nolint:gosec // at most 200 lines
		lines.Quantities = append(lines.Quantities, int64(l.Quantity))
		lines.Amounts = append(lines.Amounts, int64(l.Amount))
		lines.UnitCosts = append(lines.UnitCosts, int64(l.UnitCost))
	}
	if err := r.q.InsertReversalLines(ctx, lines); err != nil {
		return wrap("insert sales reversal lines", err)
	}
	n, err := r.q.CancelOrder(ctx, sqlcgen.CancelOrderParams{
		CancelledAt: o.CancelledAt, ReversalID: o.ReversalID, HouseholdID: o.HouseholdID, StoreID: o.StoreID, ID: o.ID,
	})
	if err != nil {
		return wrap("cancel sales order", err)
	}
	if n != 1 {
		return fmt.Errorf("cancel sales order %s: %d rows", o.ID, n)
	}
	return nil
}

// List implements app.OrderRepository.
func (r Orders) List(ctx context.Context, householdID, storeID uuid.UUID, f app.OrderFilter) ([]app.OrderView, error) {
	var status *string
	if f.Status != nil {
		code := statusCode[*f.Status]
		status = &code
	}
	rows, err := r.q.ListOrders(ctx, sqlcgen.ListOrdersParams{
		HouseholdID: householdID, StoreID: storeID, BusinessDate: pgDate(f.Day), CreatedBy: f.CreatedBy, Status: status,
		Before: f.Before, RowLimit: int32(f.Limit), //nolint:gosec // the use case caps it at 101
	})
	if err != nil {
		return nil, wrap("list sales orders", err)
	}
	out := make([]app.OrderView, 0, len(rows))
	for _, row := range rows {
		state, err := toState(orderHeader{
			ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, Number: row.Number, BusinessDate: row.BusinessDate,
			Status: row.Status, Subtotal: row.Subtotal, DiscountType: row.DiscountType, DiscountValue: row.DiscountValue,
			DiscountAmount: row.DiscountAmount, Total: row.Total, Note: row.Note, RequestHash: row.RequestHash,
			CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, CompletedBy: row.CompletedBy, CompletedAt: row.CompletedAt,
			CancelledAt: row.CancelledAt, ReversalID: row.ReversalID,
			CustomerID: row.CustomerID, CustomerName: row.CustomerName, CustomerPhone: row.CustomerPhone,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, app.OrderView{OrderState: state, SellerName: row.SellerName})
	}
	return out, nil
}

func header(o sqlcgen.SalesOrder) orderHeader {
	return orderHeader{
		ID: o.ID, HouseholdID: o.HouseholdID, StoreID: o.StoreID, Number: o.Number, BusinessDate: o.BusinessDate,
		Status: o.Status, Subtotal: o.Subtotal, DiscountType: o.DiscountType, DiscountValue: o.DiscountValue,
		DiscountAmount: o.DiscountAmount, Total: o.Total, Note: o.Note, RequestHash: o.RequestHash,
		CreatedBy: o.CreatedBy, CreatedAt: o.CreatedAt, CompletedBy: o.CompletedBy, CompletedAt: o.CompletedAt,
		CancelledAt: o.CancelledAt, ReversalID: o.ReversalID,
		CustomerID: o.CustomerID, CustomerName: o.CustomerName, CustomerPhone: o.CustomerPhone,
	}
}

func (r Orders) lines(ctx context.Context, householdID, storeID, id uuid.UUID) ([]domain.Line, error) {
	rows, err := r.q.ListOrderLines(ctx, sqlcgen.ListOrderLinesParams{HouseholdID: householdID, StoreID: storeID, OrderID: id})
	if err != nil {
		return nil, wrap("list sales order lines", err)
	}
	out := make([]domain.Line, 0, len(rows))
	for _, l := range rows {
		line := domain.Line{
			LineNo: int(l.LineNo), ProductID: l.ProductID, ProductName: l.ProductName, Unit: l.Unit,
			Quantity: kernel.Quantity(l.Quantity), UnitPrice: kernel.Money(l.UnitPrice), LineTotal: kernel.Money(l.LineTotal),
			UnitCost: kernel.Money(l.UnitCost), CostMissing: l.CostMissing, SerialUnitID: l.SerialUnitID,
		}
		if l.Serial != nil {
			line.Serial = kernel.Serial(*l.Serial)
		}
		if err := json.Unmarshal(l.Options, &line.Options); err != nil {
			return nil, fmt.Errorf("sales order %s line %d options: %w", id, l.LineNo, err)
		}
		if len(line.Options) == 0 {
			line.Options = nil // as the order was built: no options
		}
		if l.WarrantyUntil.Valid {
			d := kernel.DateOf(l.WarrantyUntil.Time)
			line.WarrantyUntil = &d
		}
		out = append(out, line)
	}
	return out, nil
}

// ListByCustomer implements app.OrderRepository.
func (r Orders) ListByCustomer(ctx context.Context, householdID, storeID, customerID uuid.UUID, before *uuid.UUID, limit int) ([]app.OrderView, error) {
	rows, err := r.q.ListCustomerOrders(ctx, sqlcgen.ListCustomerOrdersParams{
		HouseholdID: householdID, StoreID: storeID, CustomerID: &customerID, Before: before,
		RowLimit: int32(limit), //nolint:gosec // the use case caps it at 101
	})
	if err != nil {
		return nil, wrap("list customer orders", err)
	}
	out := make([]app.OrderView, 0, len(rows))
	for _, row := range rows {
		state, err := toState(orderHeader{
			ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, Number: row.Number, BusinessDate: row.BusinessDate,
			Status: row.Status, Subtotal: row.Subtotal, DiscountType: row.DiscountType, DiscountValue: row.DiscountValue,
			DiscountAmount: row.DiscountAmount, Total: row.Total, Note: row.Note, RequestHash: row.RequestHash,
			CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, CompletedBy: row.CompletedBy, CompletedAt: row.CompletedAt,
			CancelledAt: row.CancelledAt, ReversalID: row.ReversalID,
			CustomerID: row.CustomerID, CustomerName: row.CustomerName, CustomerPhone: row.CustomerPhone,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, app.OrderView{OrderState: state, SellerName: row.SellerName})
	}
	return out, nil
}

// Purchases implements app.OrderRepository.
func (r Orders) Purchases(ctx context.Context, householdID, customerID uuid.UUID, storeID *uuid.UUID) (map[uuid.UUID]app.Purchase, error) {
	rows, err := r.q.CustomerPurchases(ctx, sqlcgen.CustomerPurchasesParams{
		HouseholdID: householdID, CustomerID: &customerID, StoreID: storeID,
	})
	if err != nil {
		return nil, wrap("customer purchases", err)
	}
	out := make(map[uuid.UUID]app.Purchase, len(rows))
	for _, row := range rows {
		out[row.StoreID] = app.Purchase{OrderCount: int(row.OrderCount), Total: kernel.Money(row.Total)}
	}
	return out, nil
}

// lineOptions encodes the options of a line as the JSON array the column
// holds: [] for none, never null.
func lineOptions(opts []domain.LineOption) ([]byte, error) {
	if opts == nil {
		opts = []domain.LineOption{}
	}
	b, err := json.Marshal(opts)
	if err != nil {
		return nil, fmt.Errorf("encode line options: %w", err)
	}
	return b, nil
}
