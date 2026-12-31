package domain

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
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
	TrackingSerial                 // one unit per serial, at its own cost (UC-18, BR-09)
)

// Product is what an order needs of a catalog product.
type Product struct {
	ID        uuid.UUID
	Name      string
	Unit      string
	SellPrice kernel.Money
	Sellable  bool // active and marked for sale
	Tracking  StockTracking
	// WarrantyMonths is how long a unit sold now is under warranty (BR-12):
	// 0 without one, or in a store without serial.warranty.
	WarrantyMonths int
	// OptionGroups are the groups of options the product carries, in
	// display order (UC-10); Recipe is what a serving takes from stock
	// (UC-11), empty without one.
	OptionGroups []OptionGroup
	Recipe       []Ingredient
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
	// The unit a serial line sold, its serial and its last day of warranty
	// as at the sale (BR-10, BR-12).
	SerialUnitID  *uuid.UUID
	Serial        kernel.Serial
	WarrantyUntil *kernel.Date
	// Options are the options chosen, in UnitPrice already (BR-16).
	Options []LineOption
	// recipe is what a serving takes from stock as the order is priced;
	// not stored: the movements are the record (M7 plan Q9).
	recipe []Ingredient
}

// PricedOrder is a draft checked against the catalog, before stock is taken.
type PricedOrder struct {
	draft          OrderDraft
	lines          []Line
	subtotal       kernel.Money
	discountAmount kernel.Money
	// warranty is the warranty of each serial line's product, by line number.
	warranty map[int]int
	// deposits is the deposit holding each unit, set by TakeDeposits.
	deposits map[uuid.UUID]uuid.UUID
	// needs marks the lines that take ingredients, set by IngredientNeeds;
	// nil until it runs.
	needs map[int]bool
}

// Price checks the draft against the store's products and prices it
// (UC-16). products must hold every product of the store that the draft
// names; one that is missing is not sold here. The checks run in this
// order, so the most fixable problem shows first: the lines themselves,
// prices that moved (Q1), the discount cap (Q8), the payments (BR-18).
func (d OrderDraft) Price(products map[uuid.UUID]Product, limit DiscountLimit) (PricedOrder, error) {
	var f fieldErrors
	var moved []kernel.FieldError
	p := PricedOrder{draft: d, warranty: map[int]int{}}
	for i, l := range d.lines {
		field := fmt.Sprintf("lines[%d].", i)
		prod, ok := products[l.ProductID]
		var line Line
		if d.saved != nil {
			line, ok = priceSaved(&f, field, d.saved[i], prod, ok)
		} else {
			line, ok = priceLine(&f, &moved, field, l, prod, ok)
		}
		if !ok {
			continue
		}
		p.lines = append(p.lines, line)
		if l.SerialUnitID != nil {
			p.warranty[l.LineNo] = prod.WarrantyMonths
		}
		p.subtotal += line.LineTotal // at most 200 × 100 billion: no overflow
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

// priceLine checks a line of the till against its product (ok: found in
// the store) and prices it with its options (UC-10, UC-16). A price that
// moved is added to moved (Q1); other problems to f, returning false.
func priceLine(f *fieldErrors, moved *[]kernel.FieldError, field string, l DraftLine, prod Product, ok bool) (Line, bool) {
	switch {
	case !ok || !prod.Sellable:
		f.add(field+"productId", "Sản phẩm không còn bán")
		return Line{}, false
	case prod.Tracking == TrackingSerial && l.SerialUnitID == nil:
		f.add(field+"serialUnitId", "Hãy chọn máy cần bán")
		return Line{}, false
	case prod.Tracking != TrackingSerial && l.SerialUnitID != nil:
		f.add(field+"serialUnitId", "Sản phẩm này không bán theo serial")
		return Line{}, false
	case prod.Tracking != TrackingNone && prod.Tracking != TrackingQuantity && prod.Tracking != TrackingSerial:
		f.add(field+"productId", "Sản phẩm không bán được")
		return Line{}, false
	}
	opts, delta, problem := prod.chooseOptions(l.OptionIDs)
	if problem != "" {
		f.add(field+"optionIds", problem)
		return Line{}, false
	}
	if price := prod.SellPrice + delta; price != l.UnitPrice {
		*moved = append(*moved, kernel.FieldError{Field: field + "unitPrice", Message: "Giá mới: " + price.String()})
	}
	total, err := l.Quantity.MulMoney(l.UnitPrice)
	if err != nil || total > maxAmount {
		f.add(field+"quantity", "Thành tiền quá lớn")
		return Line{}, false
	}
	return Line{
		LineNo: l.LineNo, ProductID: l.ProductID, ProductName: prod.Name, Unit: prod.Unit,
		Tracking: prod.Tracking, Quantity: l.Quantity, UnitPrice: l.UnitPrice, LineTotal: total,
		SerialUnitID: l.SerialUnitID, Options: opts, recipe: prod.Recipe,
	}, true
}

// priceSaved takes a line of an open order as it was saved: its name,
// price and options then, so a product no longer sold is still paid for
// (M7 plan Q11). What it takes from stock is the product's recipe now
// (BR-14).
func priceSaved(f *fieldErrors, field string, l OpenLine, prod Product, ok bool) (Line, bool) {
	switch {
	case !ok:
		f.add(field+"productId", "Không tìm thấy sản phẩm ở cửa hàng")
		return Line{}, false
	case prod.Tracking != TrackingNone && prod.Tracking != TrackingQuantity:
		f.add(field+"productId", "Đơn theo bàn không bán hàng có serial")
		return Line{}, false
	}
	total, err := l.Quantity.MulMoney(l.UnitPrice)
	if err != nil || total > maxAmount {
		f.add(field+"quantity", "Thành tiền quá lớn")
		return Line{}, false
	}
	return Line{
		LineNo: l.LineNo, ProductID: l.ProductID, ProductName: l.ProductName, Unit: l.Unit,
		Tracking: prod.Tracking, Quantity: l.Quantity, UnitPrice: l.UnitPrice, LineTotal: total,
		Options: slices.Clone(l.Options), recipe: prod.Recipe,
	}, true
}

// Lines returns the priced lines, without cost yet.
func (p PricedOrder) Lines() []Line { return p.lines }

// DepositRef is what an order needs of a deposit it takes off (UC-19).
type DepositRef struct {
	ID, CustomerID, SerialUnitID uuid.UUID
	Amount                       kernel.Money
	Active                       bool
}

// TakeDeposits checks the order's DEPOSIT payments against the deposits
// they name (BR-18): each active, of a unit the order sells, for exactly
// its amount, and of the order's customer. deposits must hold every
// deposit of DepositIDs that exists. After it, DepositFor names the deposit
// a unit may be sold from.
func (p *PricedOrder) TakeDeposits(deposits map[uuid.UUID]DepositRef) error {
	units := map[uuid.UUID]bool{}
	for _, l := range p.lines {
		if l.SerialUnitID != nil {
			units[*l.SerialUnitID] = true
		}
	}
	var f []kernel.FieldError
	taken := map[uuid.UUID]uuid.UUID{}
	for i, pay := range p.draft.payments {
		if pay.Method != PaymentDeposit {
			continue
		}
		field := fmt.Sprintf("payments[%d].depositId", i)
		dep, ok := deposits[*pay.DepositID]
		switch {
		case !ok || !dep.Active:
			f = append(f, kernel.FieldError{Field: field, Message: "Phiếu cọc không còn giữ máy"})
		case !units[dep.SerialUnitID]:
			f = append(f, kernel.FieldError{Field: field, Message: "Máy của phiếu cọc không có trong đơn"})
		case dep.Amount != pay.Amount:
			f = append(f, kernel.FieldError{Field: fmt.Sprintf("payments[%d].amount", i),
				Message: "Tiền cọc là " + dep.Amount.String() + " đ"})
		case p.draft.customer == nil || *p.draft.customer != dep.CustomerID:
			f = append(f, kernel.FieldError{Field: "customerId", Message: "Đơn trừ cọc phải đúng khách đã đặt cọc"})
		default:
			taken[dep.SerialUnitID] = dep.ID
		}
	}
	if f != nil {
		return ErrDepositMismatch.WithFields(f...)
	}
	p.deposits = taken
	return nil
}

// DepositFor returns the deposit the order takes off for a unit, or nil.
func (p PricedOrder) DepositFor(unitID uuid.UUID) *uuid.UUID {
	if id, ok := p.deposits[unitID]; ok {
		return &id
	}
	return nil
}

// SerialCost is what Inventory gave for a unit sold on a line: its serial
// and its own cost (BR-09, BR-10).
type SerialCost struct {
	Serial   kernel.Serial
	UnitCost kernel.Money
}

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
	// Serials holds the unit of every serial line, by line number.
	Serials map[int]SerialCost
	// Ingredients holds the cost of a serving's ingredients for every line
	// IngredientNeeds found taking some, by line number (UC-11).
	Ingredients map[int]LineCost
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
	if p.needs == nil && p.mayNeedIngredients() {
		return Order{}, errors.New("sales: complete before IngredientNeeds")
	}
	for no := range c.Ingredients {
		if !p.needs[no] {
			return Order{}, fmt.Errorf("sales: line %d: ingredient cost given for no ingredients", no)
		}
	}
	day := kernel.BusinessDate(c.At)
	lines := make([]Line, len(p.lines))
	for i, l := range p.lines {
		ing, ok := c.Ingredients[l.LineNo]
		if ok != p.needs[l.LineNo] || ing.UnitCost < 0 || (ing.Missing && ing.UnitCost != 0) {
			return Order{}, fmt.Errorf("sales: line %d: ingredient cost given %v (%+v)", l.LineNo, ok, ing)
		}
		unit, ok := c.Serials[l.LineNo]
		if ok != (l.Tracking == TrackingSerial) || (ok && (unit.Serial == "" || unit.UnitCost < 0)) {
			return Order{}, fmt.Errorf("sales: line %d: unit given %v (%+v) for tracking %d", l.LineNo, ok, unit, l.Tracking)
		}
		if ok {
			// BR-12: from the day of sale, for the product's months now.
			l.Serial, l.UnitCost = unit.Serial, unit.UnitCost
			if m := p.warranty[l.LineNo]; m > 0 {
				until := day.AddMonthsClamped(m)
				l.WarrantyUntil = &until
			}
			lines[i] = l.addCost(ing)
			continue
		}
		cost, ok := c.Costs[l.LineNo]
		if ok != (l.Tracking == TrackingQuantity) {
			return Order{}, fmt.Errorf("sales: line %d: cost given %v for tracking %d", l.LineNo, ok, l.Tracking)
		}
		if cost.UnitCost < 0 || (cost.Missing && cost.UnitCost != 0) {
			return Order{}, fmt.Errorf("sales: line %d: bad cost %+v", l.LineNo, cost)
		}
		l.UnitCost, l.CostMissing = cost.UnitCost, cost.Missing
		lines[i] = l.addCost(ing)
	}
	return Order{OrderState{
		ID: d.id, HouseholdID: c.HouseholdID, StoreID: c.StoreID, Number: OrderNumber(day, c.Seq),
		BusinessDate: day, Status: StatusCompleted, Subtotal: p.subtotal, Discount: d.discount,
		DiscountAmount: p.discountAmount, Total: p.Total(), Note: d.note, RequestHash: d.Hash(), Customer: c.Customer,
		CreatedBy: c.By, CreatedAt: c.At, CompletedBy: &c.By, CompletedAt: &c.At,
		Lines: lines, Payments: d.payments,
	}}, nil
}

// mayNeedIngredients reports whether a line has a recipe or options, whose
// ingredients IngredientNeeds must work out before Complete.
func (p PricedOrder) mayNeedIngredients() bool {
	return slices.ContainsFunc(p.lines, func(l Line) bool { return len(l.recipe) > 0 || len(l.Options) > 0 })
}

// addCost adds what a serving's ingredients cost to the line's own cost
// (M7 plan Q8). An ingredient without a cost leaves the whole line without
// one (BR-28), stored as 0.
func (l Line) addCost(ing LineCost) Line {
	switch {
	case ing.Missing || l.CostMissing:
		l.UnitCost, l.CostMissing = 0, l.CostMissing || ing.Missing
	default:
		l.UnitCost += ing.UnitCost // both far below int64 limits
	}
	return l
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

// SerialLines returns the lines that sold a unit.
func (s OrderState) SerialLines() []Line {
	var out []Line
	for _, l := range s.Lines {
		if l.SerialUnitID != nil {
			out = append(out, l)
		}
	}
	return out
}

// OptionIDs lists the options the order's lines took, each once (UC-10).
func (s OrderState) OptionIDs() []uuid.UUID {
	var ids []uuid.UUID
	seen := map[uuid.UUID]bool{}
	for _, l := range s.Lines {
		for _, o := range l.Options {
			if !seen[o.OptionID] {
				seen[o.OptionID] = true
				ids = append(ids, o.OptionID)
			}
		}
	}
	return ids
}

// DepositIDs lists the deposits the order took off.
func (s OrderState) DepositIDs() []uuid.UUID {
	var ids []uuid.UUID
	for _, p := range s.Payments {
		if p.DepositID != nil {
			ids = append(ids, *p.DepositID)
		}
	}
	return ids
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
