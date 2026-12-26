package domain

import (
	"bytes"
	"fmt"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// StockTracking is how a product's stock is followed, as sales sees it (BR-07).
type StockTracking int

// Stock tracking kinds. The zero value is invalid.
const (
	TrackingUnknown  StockTracking = iota
	TrackingNone                   // made to order or a service: no stock, cost 0 for now (Q3)
	TrackingQuantity               // counted stock: sold at the average cost (BR-10)
	TrackingSerial                 // one unit per serial: not sold until M6
)

// Product is what an order needs of a catalog product.
type Product struct {
	ID        uuid.UUID
	Name      string
	Unit      string
	SellPrice kernel.Money
	Sellable  bool // active and marked for sale
	Tracking  StockTracking
}

// DiscountLimit is the largest discount a seller may give, in percent of the
// subtotal: the store's cap for staff, 100 for managers and owners (Q8).
type DiscountLimit int64

// NoDiscountLimit lets a seller discount up to the whole subtotal.
const NoDiscountLimit DiscountLimit = 100

// Status of an order.
type Status int

// Order statuses. OPEN is for table orders (M7).
const (
	StatusUnknown Status = iota
	StatusOpen
	StatusCompleted
	StatusCancelled
)

// Line is a sold line: what the product was when sold (BR-10, BR-16).
type Line struct {
	LineNo      int
	ProductID   uuid.UUID
	ProductName string
	Unit        string
	Tracking    StockTracking // not stored: tracking never changes (BR-07)
	Quantity    kernel.Quantity
	UnitPrice   kernel.Money
	LineTotal   kernel.Money
	UnitCost    kernel.Money
	CostMissing bool // sold before the product had a cost (BR-28)
}

// PricedOrder is a draft checked against the catalog, before stock is taken.
type PricedOrder struct {
	draft          OrderDraft
	lines          []Line
	subtotal       kernel.Money
	discountAmount kernel.Money
}

// Price checks the draft against the store's products and prices it
// (UC-16). products must hold every product of the store that the draft
// names; one that is missing is not sold here. The checks run in this
// order, so the most fixable problem shows first: the lines themselves,
// prices that moved (Q1), the discount cap (Q8), the payments (BR-18).
func (d OrderDraft) Price(products map[uuid.UUID]Product, limit DiscountLimit) (PricedOrder, error) {
	var f fieldErrors
	var moved []kernel.FieldError
	p := PricedOrder{draft: d}
	for i, l := range d.lines {
		field := fmt.Sprintf("lines[%d].", i)
		prod, ok := products[l.ProductID]
		switch {
		case !ok || !prod.Sellable:
			f.add(field+"productId", "Sản phẩm không còn bán")
			continue
		case prod.Tracking == TrackingSerial:
			f.add(field+"productId", "Hàng có số serial chưa bán được ở màn này")
			continue
		case prod.Tracking != TrackingNone && prod.Tracking != TrackingQuantity:
			f.add(field+"productId", "Sản phẩm không bán được")
			continue
		case prod.SellPrice != l.UnitPrice:
			moved = append(moved, kernel.FieldError{Field: field + "unitPrice",
				Message: "Giá mới: " + prod.SellPrice.String()})
		}
		total, err := l.Quantity.MulMoney(l.UnitPrice)
		if err != nil || total > maxAmount {
			f.add(field+"quantity", "Thành tiền quá lớn")
			continue
		}
		p.lines = append(p.lines, Line{
			LineNo: l.LineNo, ProductID: l.ProductID, ProductName: prod.Name, Unit: prod.Unit,
			Tracking: prod.Tracking, Quantity: l.Quantity, UnitPrice: l.UnitPrice, LineTotal: total,
		})
		p.subtotal += total // at most 200 × 100 billion: no overflow
	}
	if err := f.err(); err != nil {
		return PricedOrder{}, err
	}
	if moved != nil {
		return PricedOrder{}, ErrPriceChanged.WithFields(moved...)
	}

	switch d.discount.Type {
	case DiscountAmount:
		p.discountAmount = kernel.Money(d.discount.Value)
		if p.discountAmount > p.subtotal {
			return PricedOrder{}, kernel.NewValidationError(kernel.FieldError{
				Field: "discount.value", Message: "Giảm nhiều hơn tiền hàng"})
		}
	case DiscountPercent:
		// BR-33: rounded to the đồng, half up. subtotal × 100 fits in int64.
		p.discountAmount = kernel.Money(kernel.DivRound(int64(p.subtotal)*d.discount.Value, 100))
	}
	// Q8, compared without division: amount / subtotal ≤ limit / 100.
	if int64(p.discountAmount)*100 > int64(limit)*int64(p.subtotal) {
		return PricedOrder{}, ErrDiscountCap.WithMessage(fmt.Sprintf("Bạn được giảm tối đa %d%% tiền hàng.", limit))
	}

	var paid kernel.Money
	for _, pay := range d.payments {
		paid += pay.Amount
	}
	if total := p.Total(); paid != total {
		return PricedOrder{}, ErrPaymentMismatch.WithMessage(fmt.Sprintf(
			"Khách trả %s đ nhưng đơn là %s đ.", paid, total))
	}
	return p, nil
}

// Lines returns the priced lines, without cost yet.
func (p PricedOrder) Lines() []Line { return p.lines }

// Total is the subtotal less the discount.
func (p PricedOrder) Total() kernel.Money { return p.subtotal - p.discountAmount }

// LineCost is the cost Inventory gave for a QUANTITY line (BR-10, BR-28).
type LineCost struct {
	UnitCost kernel.Money
	Missing  bool
}

// Completion is what completing an order adds to it.
type Completion struct {
	HouseholdID, StoreID, By uuid.UUID
	At                       time.Time
	// Seq is the order's place in its business day, from 1 (Q11).
	Seq int
	// Costs holds the cost of every QUANTITY line, by line number, and of
	// no other line: a NONE product costs 0 and is not flagged (Q3).
	Costs map[int]LineCost
	// Customer is the draft's customer as they are now, nil without one.
	Customer *Customer
}

// Customer is who bought, as the order keeps them: their name and phone
// when sold, whatever they change to later (M5 plan Q14).
type Customer struct {
	ID    uuid.UUID
	Name  string
	Phone *kernel.Phone
}

// OrderNumber is the number printed on an order: yyMMdd-NNN, NNN counting
// from 001 each business day and growing past three digits if need be.
func OrderNumber(day kernel.Date, seq int) string {
	return fmt.Sprintf("%02d%02d%02d-%03d", day.Year%100, int(day.Month), day.Day, seq)
}

// Complete turns the priced order into a completed order (UC-16). Its
// business date is the Vietnam date of c.At (BR-25).
func (p PricedOrder) Complete(c Completion) (Order, error) {
	if c.Seq <= 0 {
		return Order{}, fmt.Errorf("sales: order sequence %d", c.Seq)
	}
	d := p.draft
	if (d.customer == nil) != (c.Customer == nil) || (d.customer != nil && *d.customer != c.Customer.ID) {
		return Order{}, fmt.Errorf("sales: customer %v given for draft customer %v", c.Customer, d.customer)
	}
	lines := make([]Line, len(p.lines))
	for i, l := range p.lines {
		cost, ok := c.Costs[l.LineNo]
		if ok != (l.Tracking == TrackingQuantity) {
			return Order{}, fmt.Errorf("sales: line %d: cost given %v for tracking %d", l.LineNo, ok, l.Tracking)
		}
		if cost.UnitCost < 0 || (cost.Missing && cost.UnitCost != 0) {
			return Order{}, fmt.Errorf("sales: line %d: bad cost %+v", l.LineNo, cost)
		}
		l.UnitCost, l.CostMissing = cost.UnitCost, cost.Missing
		lines[i] = l
	}
	day := kernel.BusinessDate(c.At)
	return Order{OrderState{
		ID: d.id, HouseholdID: c.HouseholdID, StoreID: c.StoreID, Number: OrderNumber(day, c.Seq),
		BusinessDate: day, Status: StatusCompleted, Subtotal: p.subtotal, Discount: d.discount,
		DiscountAmount: p.discountAmount, Total: p.Total(), Note: d.note, RequestHash: d.Hash(), Customer: c.Customer,
		CreatedBy: c.By, CreatedAt: c.At, CompletedBy: &c.By, CompletedAt: &c.At,
		Lines: lines, Payments: d.payments,
	}}, nil
}

// OrderState is the stored form of an Order.
type OrderState struct {
	ID, HouseholdID, StoreID uuid.UUID
	Number                   string
	BusinessDate             kernel.Date
	Status                   Status
	Customer                 *Customer // nil when sold to no one in particular
	Subtotal                 kernel.Money
	Discount                 DiscountInput
	DiscountAmount           kernel.Money
	Total                    kernel.Money
	Note                     string
	RequestHash              []byte
	CreatedBy                uuid.UUID
	CreatedAt                time.Time
	CompletedBy              *uuid.UUID
	CompletedAt              *time.Time
	CancelledAt              *time.Time
	ReversalID               *uuid.UUID
	Lines                    []Line
	Payments                 []Payment
}

// Debt is what the customer still owes for the order when sold: the sum of
// its DEBT payments (M5 plan Q1).
func (s OrderState) Debt() kernel.Money {
	var debt kernel.Money
	for _, p := range s.Payments {
		if p.Method == PaymentDebt {
			debt += p.Amount
		}
	}
	return debt
}

// Order is a sale. A completed order never changes: it can only be
// cancelled, by a reversal (BR-15).
type Order struct{ s OrderState }

// RestoreOrder rebuilds a stored order.
func RestoreOrder(s OrderState) Order { return Order{s} }

// State returns the stored form.
func (o Order) State() OrderState { return o.s }

// CheckResend decides what a resent id means (BR-17, Q7): the same order
// of the same store is answered with the stored order (nil); anything else
// is ErrDocumentIDTaken.
func (o Order) CheckResend(storeID uuid.UUID, d OrderDraft) error {
	if o.s.StoreID != storeID || !bytes.Equal(o.s.RequestHash, d.Hash()) {
		return ErrDocumentIDTaken
	}
	return nil
}
