package domain

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

const (
	maxOrderLines = 200
	maxPayments   = 10
	// maxAmount keeps every price, line and payment far from int64 limits:
	// 200 lines of 100 billion still add up exactly.
	maxAmount kernel.Money = 100_000_000_000
)

// PaymentMethod is how part of an order was paid (TAX-02). The zero value is
// invalid.
type PaymentMethod int

// Payment methods. DEBT needs a customer (BR-19) and DEPOSIT a deposit (M6).
const (
	PaymentUnknown PaymentMethod = iota
	PaymentCash
	PaymentBankTransfer
	PaymentEWallet
	PaymentDebt
	PaymentDeposit
)

// NeedsAccount reports whether the method is paid into a bank account or a
// wallet of the business entity (Q4).
func (m PaymentMethod) NeedsAccount() bool {
	return m == PaymentBankTransfer || m == PaymentEWallet
}

// DiscountType is how an order-level discount is given. The zero value is
// "no discount".
type DiscountType int

// Discount types.
const (
	DiscountNone DiscountType = iota
	DiscountAmount
	DiscountPercent
)

// LineInput is one line of the till: a product, a quantity as decimal text,
// and the unit price the till showed (Q1), with its options in it (UC-10).
// A serial product's line names the unit sold, with quantity 1 (UC-18).
type LineInput struct {
	ProductID    uuid.UUID
	Quantity     string
	UnitPrice    int64
	SerialUnitID *uuid.UUID
	OptionIDs    []uuid.UUID
}

// PaymentInput is one way the customer paid. Tendered is what they handed
// over, for cash only, to print the change.
type PaymentInput struct {
	Method    PaymentMethod
	AccountID *uuid.UUID
	Amount    int64
	Tendered  *int64
	// DepositID is the deposit a DEPOSIT payment takes off (UC-19, BR-18).
	DepositID *uuid.UUID
}

// DiscountInput is the order-level discount: an amount in VND or a
// percentage.
type DiscountInput struct {
	Type  DiscountType
	Value int64
}

// OrderInput is an order as the till sends it.
type OrderInput struct {
	// CustomerID is who bought; it is required with a DEBT payment (BR-19).
	CustomerID *uuid.UUID
	Note       string
	Discount   DiscountInput
	Lines      []LineInput
	Payments   []PaymentInput
}

// DraftLine is a checked line, not yet priced. Fields added after M4 are
// left out of the hash when empty, so an order of M4 hashes as it did.
type DraftLine struct {
	LineNo       int
	ProductID    uuid.UUID
	Quantity     kernel.Quantity
	UnitPrice    kernel.Money
	SerialUnitID *uuid.UUID  `json:",omitempty"`
	OptionIDs    []uuid.UUID `json:",omitempty"`
}

// Payment is a checked payment.
type Payment struct {
	PaymentNo int
	Method    PaymentMethod
	AccountID *uuid.UUID
	Amount    kernel.Money
	Tendered  *kernel.Money
	DepositID *uuid.UUID `json:",omitempty"`
}

// Change is what the cashier hands back: zero unless cash was overpaid.
func (p Payment) Change() kernel.Money {
	if p.Tendered == nil {
		return 0
	}
	return *p.Tendered - p.Amount
}

// OrderDraft is an order form whose shape is valid: what it says about
// products and prices is checked by Price against the catalog.
type OrderDraft struct {
	id uuid.UUID
	// saved holds the lines of an open order being paid, priced when they
	// were saved (M7 plan Q11), line for line with lines; nil otherwise.
	saved    []OpenLine
	customer *uuid.UUID
	note     string
	discount DiscountInput
	lines    []DraftLine
	payments []Payment
	hash     [sha256.Size]byte
}

// NewOrderDraft checks the form and reports every problem at once (UC-16,
// M4 plan Q9 and Q10). id is the client's UUID v7 (BR-17).
func NewOrderDraft(id uuid.UUID, in OrderInput) (OrderDraft, error) {
	var f fieldErrors
	d := OrderDraft{id: id}
	switch {
	case len(in.Lines) == 0:
		f.add("lines", "Đơn cần ít nhất một món")
	case len(in.Lines) > maxOrderLines:
		f.add("lines", fmt.Sprintf("Một đơn tối đa %d dòng", maxOrderLines))
	}
	seen, units := map[string]bool{}, map[uuid.UUID]bool{}
	for i, l := range in.Lines {
		field := fmt.Sprintf("lines[%d].", i)
		line := DraftLine{LineNo: i + 1, ProductID: l.ProductID, UnitPrice: kernel.Money(l.UnitPrice), SerialUnitID: l.SerialUnitID,
			OptionIDs: checkOptionIDs(&f, field, l.OptionIDs)}
		// One line per product and choice of options, but a serial product
		// has a line per unit.
		key := lineKey(line)
		switch {
		case l.SerialUnitID != nil && units[*l.SerialUnitID]:
			f.add(field+"serialUnitId", "Máy này đã có ở dòng khác")
		case l.SerialUnitID != nil:
			units[*l.SerialUnitID] = true
		case seen[key]:
			f.add(field+"productId", "Sản phẩm đã có ở dòng khác")
		default:
			seen[key] = true
		}
		q, err := kernel.ParseQuantity(l.Quantity)
		switch {
		case err != nil:
			f.add(field+"quantity", "Số lượng tối đa 3 chữ số thập phân")
		case q <= 0:
			f.add(field+"quantity", "Số lượng phải lớn hơn 0")
		case l.SerialUnitID != nil && q != kernel.QuantityOf(1):
			f.add(field+"quantity", "Mỗi máy một dòng, số lượng 1")
		default:
			line.Quantity = q
		}
		if line.UnitPrice < 0 || line.UnitPrice > maxAmount {
			f.add(field+"unitPrice", "Giá bán không hợp lệ")
		}
		d.lines = append(d.lines, line)
	}
	return d.finish(&f, in)
}

// NewSavedOrderDraft is the draft that pays open order id: its lines as
// saved, at the prices they were saved with (M7 plan Q11), and the rest
// from in, whose lines are ignored (UC-17).
func NewSavedOrderDraft(id uuid.UUID, in OrderInput, lines []OpenLine) (OrderDraft, error) {
	var f fieldErrors
	d := OrderDraft{id: id, saved: slices.Clone(lines)}
	if len(lines) == 0 {
		f.add("lines", "Đơn chưa có món")
	}
	for _, l := range lines {
		d.lines = append(d.lines, DraftLine{LineNo: l.LineNo, ProductID: l.ProductID, Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, OptionIDs: optionIDs(l.Options)})
	}
	return d.finish(&f, in)
}

// checkOptionIDs checks the options a line names, each once (UC-10);
// whether they suit the product is for Price.
func checkOptionIDs(f *fieldErrors, field string, ids []uuid.UUID) []uuid.UUID {
	if len(ids) > maxLineOptions {
		f.add(field+"optionIds", fmt.Sprintf("Tối đa %d lựa chọn một món", maxLineOptions))
		return nil
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		if seen[id] {
			f.add(field+"optionIds", "Một lựa chọn chỉ chọn một lần")
			return nil
		}
		seen[id] = true
	}
	return slices.Clone(ids)
}

// lineKey identifies a line by product and set of options, in any order.
func lineKey(l DraftLine) string {
	ids := make([]string, len(l.OptionIDs))
	for i, id := range l.OptionIDs {
		ids[i] = id.String()
	}
	slices.Sort(ids)
	return l.ProductID.String() + "/" + strings.Join(ids, ",")
}

// finish checks what every draft has besides its lines and fingerprints it.
func (d OrderDraft) finish(f *fieldErrors, in OrderInput) (OrderDraft, error) {
	d.customer, d.note, d.discount = in.CustomerID, f.text("note", in.Note, 0, 500), in.Discount

	switch in.Discount.Type {
	case DiscountNone:
		if in.Discount.Value != 0 {
			f.add("discount.value", "Không giảm giá thì để 0")
		}
	case DiscountAmount:
		if in.Discount.Value < 0 || kernel.Money(in.Discount.Value) > maxAmount {
			f.add("discount.value", "Số tiền giảm không hợp lệ")
		}
	case DiscountPercent:
		if in.Discount.Value < 0 || in.Discount.Value > 100 {
			f.add("discount.value", "Phần trăm giảm từ 0 đến 100")
		}
	default:
		f.add("discount.type", "Cách giảm giá không hợp lệ")
	}

	switch {
	case len(in.Payments) == 0:
		f.add("payments", "Hãy chọn hình thức thanh toán")
	case len(in.Payments) > maxPayments:
		f.add("payments", fmt.Sprintf("Tối đa %d khoản thanh toán", maxPayments))
	}
	cash, debt, deposits := 0, []kernel.FieldError(nil), map[uuid.UUID]bool{}
	for i, p := range in.Payments {
		field := fmt.Sprintf("payments[%d].", i)
		pay := Payment{PaymentNo: i + 1, Method: p.Method, AccountID: p.AccountID, Amount: kernel.Money(p.Amount),
			DepositID: p.DepositID}
		if pay.Amount <= 0 || pay.Amount > maxAmount {
			f.add(field+"amount", "Số tiền phải lớn hơn 0")
		}
		switch p.Method {
		case PaymentCash:
			if cash++; cash > 1 {
				f.add(field+"method", "Chỉ một khoản tiền mặt")
			}
		case PaymentBankTransfer, PaymentEWallet:
		case PaymentDebt:
			// Any number of DEBT payments add up to the order's debt (M5 Q1).
			if in.CustomerID == nil {
				debt = append(debt, kernel.FieldError{Field: field + "method", Message: "Bán nợ cần chọn khách hàng"})
			}
		case PaymentDeposit:
			// Which deposit, and whether it matches, is checked by
			// TakeDeposits (BR-18).
			switch {
			case p.DepositID == nil:
				f.add(field+"depositId", "Hãy chọn phiếu cọc")
			case deposits[*p.DepositID]:
				f.add(field+"depositId", "Phiếu cọc đã trừ ở khoản khác")
			default:
				deposits[*p.DepositID] = true
			}
		default:
			f.add(field+"method", "Hình thức thanh toán không hợp lệ")
		}
		if p.DepositID != nil && p.Method != PaymentDeposit {
			f.add(field+"depositId", "Chỉ khoản trừ tiền cọc mới có phiếu cọc")
		}
		if p.AccountID != nil && !p.Method.NeedsAccount() {
			f.add(field+"accountId", "Chỉ chọn tài khoản khi chuyển khoản hoặc ví điện tử")
		}
		if p.Tendered != nil {
			t := kernel.Money(*p.Tendered)
			switch {
			case p.Method != PaymentCash:
				f.add(field+"tendered", "Chỉ ghi tiền khách đưa khi trả tiền mặt")
			case t < pay.Amount || t > maxAmount:
				f.add(field+"tendered", "Tiền khách đưa không đủ")
			default:
				pay.Tendered = &t
			}
		}
		d.payments = append(d.payments, pay)
	}
	if err := f.err(); err != nil {
		return OrderDraft{}, err
	}
	if debt != nil {
		return OrderDraft{}, ErrDebtNeedsCustomer.WithFields(debt...)
	}
	d.hash = d.computeHash()
	return d, nil
}

// computeHash fingerprints the checked content, so a resend with the same
// id is recognised whatever the JSON spacing or "2" versus "2.000" (Q7).
// Struct fields marshal in declaration order, which keeps it stable. An
// order without a customer leaves the field out, so it hashes as in M4.
func (d OrderDraft) computeHash() [sha256.Size]byte {
	b, err := json.Marshal(struct {
		Customer *uuid.UUID `json:",omitempty"`
		Note     string
		Discount DiscountInput
		Lines    []DraftLine
		Payments []Payment
	}{d.customer, d.note, d.discount, d.lines, d.payments})
	if err != nil {
		panic(fmt.Sprintf("sales: hash order: %v", err)) // plain values always marshal
	}
	return sha256.Sum256(b)
}

// ID returns the client's id of the order.
func (d OrderDraft) ID() uuid.UUID { return d.id }

// Hash returns the fingerprint of the order's content.
func (d OrderDraft) Hash() []byte { return d.hash[:] }

// ProductIDs lists the products of the order in line order.
func (d OrderDraft) ProductIDs() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(d.lines))
	for _, l := range d.lines {
		ids = append(ids, l.ProductID)
	}
	return ids
}

// Payments returns the checked payments.
func (d OrderDraft) Payments() []Payment { return d.payments }

// SerialUnitIDs lists the units the order sells, in line order.
func (d OrderDraft) SerialUnitIDs() []uuid.UUID {
	var ids []uuid.UUID
	for _, l := range d.lines {
		if l.SerialUnitID != nil {
			ids = append(ids, *l.SerialUnitID)
		}
	}
	return ids
}

// DepositIDs lists the deposits the order takes off, in payment order.
func (d OrderDraft) DepositIDs() []uuid.UUID {
	var ids []uuid.UUID
	for _, p := range d.payments {
		if p.DepositID != nil {
			ids = append(ids, *p.DepositID)
		}
	}
	return ids
}

// CustomerID returns who bought, or nil.
func (d OrderDraft) CustomerID() *uuid.UUID { return d.customer }
