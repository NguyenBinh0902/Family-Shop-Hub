package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

const (
	maxReceiptLines = 200
	maxLineSerials  = 200
	// maxLineTotal keeps receipt totals far from int64 limits.
	maxLineTotal kernel.Money = 100_000_000_000
)

// ReceiptLineInput is one line of the receipt form: a product, a quantity
// as decimal text, and what the whole line cost (Q17/18 of the M3 plan). A
// serial product's line lists its units instead, each with its cost, and
// leaves Quantity and LineTotal empty (UC-13, M6 plan Q7).
type ReceiptLineInput struct {
	ProductID uuid.UUID
	Quantity  string
	LineTotal int64
	Serials   []SerialInput
}

// SerialInput is one unit received: its IMEI or frame number as typed or
// scanned, and what it cost.
type SerialInput struct {
	Serial   string
	UnitCost int64
}

// ReceiptSerial is a checked unit of a receipt line.
type ReceiptSerial struct {
	Serial   kernel.Serial
	UnitCost kernel.Money
}

// ReceiptInput is the receipt form.
type ReceiptInput struct {
	SupplierID       *uuid.UUID
	Note             string
	PaymentMethod    PaymentMethod
	PaymentAccountID *uuid.UUID // bank account or wallet; never with cash
	Lines            []ReceiptLineInput
}

// ReceiptLine is a validated line. UnitCost is derived from the line total
// and only shown; the average cost is computed from LineTotal.
type ReceiptLine struct {
	LineNo    int
	ProductID uuid.UUID
	Quantity  kernel.Quantity
	UnitCost  kernel.Money
	LineTotal kernel.Money
	// Serials are the units of a serial product's line, nil otherwise.
	Serials []ReceiptSerial
}

// IsSerial reports whether the line received serial units.
func (l ReceiptLine) IsSerial() bool { return len(l.Serials) > 0 }

// ReceiptState is the stored form of a PurchaseReceipt.
type ReceiptState struct {
	ID               uuid.UUID // chosen by the client, so a resend finds it (Q7)
	HouseholdID      uuid.UUID
	StoreID          uuid.UUID
	SupplierID       *uuid.UUID
	ReceivedAt       time.Time
	CreatedBy        uuid.UUID
	Note             string
	Total            kernel.Money
	PaymentMethod    PaymentMethod
	PaymentAccountID *uuid.UUID
	Lines            []ReceiptLine
}

// PurchaseReceipt records goods received from a supplier. It never changes
// once written; a mistake is corrected with a stock count (UC-12).
type PurchaseReceipt struct{ s ReceiptState }

// NewPurchaseReceipt validates a receipt form and reports every problem at
// once. Which products are QUANTITY products of this store is checked by
// the use case, which knows the catalog.
func NewPurchaseReceipt(id, householdID, storeID, createdBy uuid.UUID, in ReceiptInput, receivedAt time.Time) (PurchaseReceipt, error) {
	var f fieldErrors
	r := ReceiptState{
		ID: id, HouseholdID: householdID, StoreID: storeID, SupplierID: in.SupplierID, ReceivedAt: receivedAt,
		CreatedBy: createdBy, Note: f.text("note", in.Note, 0, 500), PaymentMethod: in.PaymentMethod,
		PaymentAccountID: in.PaymentAccountID,
	}
	switch in.PaymentMethod {
	case PaymentCash:
		if in.PaymentAccountID != nil {
			f.add("paymentAccountId", "Trả tiền mặt thì không chọn tài khoản")
		}
	case PaymentBankTransfer, PaymentEWallet:
	default:
		f.add("paymentMethod", "Hãy chọn hình thức trả tiền")
	}
	switch {
	case len(in.Lines) == 0:
		f.add("lines", "Phiếu nhập cần ít nhất một dòng")
	case len(in.Lines) > maxReceiptLines:
		f.add("lines", fmt.Sprintf("Một phiếu tối đa %d dòng", maxReceiptLines))
	}
	seen := map[uuid.UUID]bool{}
	serials := map[kernel.Serial]bool{}
	var twice []kernel.FieldError // BR-11, reported once the form is valid
	for i, l := range in.Lines {
		field := fmt.Sprintf("lines[%d].", i)
		line := ReceiptLine{LineNo: i + 1, ProductID: l.ProductID, LineTotal: kernel.Money(l.LineTotal)}
		if seen[l.ProductID] {
			f.add(field+"productId", "Sản phẩm đã có ở dòng khác")
		}
		seen[l.ProductID] = true
		if l.Serials != nil {
			line = serialLine(&f, field, line, l, serials, &twice)
			r.Total += line.LineTotal // at most 200 × 200 × 100 billion: no overflow
			r.Lines = append(r.Lines, line)
			continue
		}
		q, err := kernel.ParseQuantity(l.Quantity)
		switch {
		case err != nil:
			f.add(field+"quantity", "Số lượng tối đa 3 chữ số thập phân")
		case q <= 0:
			f.add(field+"quantity", "Số lượng phải lớn hơn 0")
		default:
			line.Quantity = q
		}
		if line.LineTotal < 0 || line.LineTotal > maxLineTotal {
			f.add(field+"lineTotal", "Thành tiền từ 0 đến 100 tỷ đồng")
		} else if line.Quantity > 0 {
			// Cannot overflow: 1000 × 100 billion fits in int64.
			line.UnitCost, _ = UnitCost(line.Quantity, line.LineTotal)
		}
		r.Total += line.LineTotal // at most 200 × 100 billion: no overflow
		r.Lines = append(r.Lines, line)
	}
	if err := f.err(); err != nil {
		return PurchaseReceipt{}, err
	}
	if twice != nil {
		return PurchaseReceipt{}, ErrSerialTaken.WithFields(twice...)
	}
	return PurchaseReceipt{r}, nil
}

// serialLine checks the units of a serial product's line. Its quantity is
// the number of units and its total their costs; the shown unit cost is
// their average. A serial twice on the receipt goes to twice.
func serialLine(f *fieldErrors, field string, line ReceiptLine, l ReceiptLineInput,
	seen map[kernel.Serial]bool, twice *[]kernel.FieldError) ReceiptLine {
	if l.Quantity != "" || l.LineTotal != 0 {
		f.add(field+"quantity", "Hàng serial nhập theo từng máy, không nhập số lượng")
	}
	switch {
	case len(l.Serials) == 0:
		f.add(field+"serials", "Nhập ít nhất một IMEI/số khung")
	case len(l.Serials) > maxLineSerials:
		f.add(field+"serials", fmt.Sprintf("Một dòng tối đa %d máy", maxLineSerials))
	}
	line.LineTotal = 0
	for j, in := range l.Serials {
		sf := fmt.Sprintf("%sserials[%d].", field, j)
		cost := kernel.Money(in.UnitCost)
		if cost < 0 || cost > maxLineTotal {
			f.add(sf+"unitCost", "Giá nhập từ 0 đến 100 tỷ đồng")
		} else {
			line.LineTotal += cost
		}
		serial, err := kernel.ParseSerial(in.Serial)
		switch {
		case err != nil:
			f.add(sf+"serial", "IMEI/số khung gồm 4–40 chữ và số")
		case seen[serial]:
			*twice = append(*twice, kernel.FieldError{Field: sf + "serial", Message: "Trùng với một máy khác trong phiếu"})
		}
		seen[serial] = true
		line.Serials = append(line.Serials, ReceiptSerial{Serial: serial, UnitCost: cost})
	}
	line.Quantity = kernel.QuantityOf(int64(len(l.Serials)))
	if line.Quantity > 0 {
		line.UnitCost, _ = UnitCost(line.Quantity, line.LineTotal)
	}
	return line
}

// RestoreReceipt rebuilds a stored receipt.
func RestoreReceipt(s ReceiptState) PurchaseReceipt { return PurchaseReceipt{s} }

// State returns the stored form.
func (r PurchaseReceipt) State() ReceiptState { return r.s }

// ProductIDs lists the products of the receipt in line order.
func (r PurchaseReceipt) ProductIDs() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(r.s.Lines))
	for _, l := range r.s.Lines {
		ids = append(ids, l.ProductID)
	}
	return ids
}

// QuantityProductIDs lists the products of the receipt's quantity lines:
// those with a stock level.
func (r PurchaseReceipt) QuantityProductIDs() []uuid.UUID {
	var ids []uuid.UUID
	for _, l := range r.s.Lines {
		if !l.IsSerial() {
			ids = append(ids, l.ProductID)
		}
	}
	return ids
}

// SerialUnits returns the units the receipt brings in, in stock at their own
// cost (BR-09), each with a RECEIPT movement of +1 (BR-37, M6 plan Q8).
func (r PurchaseReceipt) SerialUnits() ([]SerialUnit, []Movement) {
	var units []SerialUnit
	var moves []Movement
	for _, l := range r.s.Lines {
		for _, s := range l.Serials {
			u := SerialUnitState{
				ID: kernel.NewID(), HouseholdID: r.s.HouseholdID, StoreID: r.s.StoreID, ProductID: l.ProductID,
				Serial: s.Serial, UnitCost: s.UnitCost, Status: SerialInStock, ReceiptID: r.s.ID, CreatedAt: r.s.ReceivedAt,
			}
			units = append(units, SerialUnit{u})
			moves = append(moves, Movement{
				ID: kernel.NewID(), ProductID: l.ProductID, Type: MovementReceipt, QuantityDelta: kernel.QuantityOf(1),
				UnitCost: s.UnitCost, RefType: RefPurchaseReceipt, RefID: r.s.ID, OccurredAt: r.s.ReceivedAt,
				CreatedBy: r.s.CreatedBy, SerialUnitID: &u.ID,
			})
		}
	}
	return units, moves
}

// Apply receives every quantity line into the given stock levels, keyed by
// product, and returns one RECEIPT movement per line (BR-37). levels must
// hold every product of QuantityProductIDs; the use case locks them first.
// Serial lines have no stock level: see SerialUnits.
func (r PurchaseReceipt) Apply(levels map[uuid.UUID]*StockLevel) ([]Movement, error) {
	out := make([]Movement, 0, len(r.s.Lines))
	for _, l := range r.s.Lines {
		if l.IsSerial() {
			continue
		}
		level, ok := levels[l.ProductID]
		if !ok {
			return nil, fmt.Errorf("inventory: no stock level for product %s", l.ProductID)
		}
		if err := level.Receive(l.Quantity, l.LineTotal); err != nil {
			return nil, err
		}
		out = append(out, Movement{
			ID: kernel.NewID(), ProductID: l.ProductID, Type: MovementReceipt, QuantityDelta: l.Quantity,
			UnitCost: l.UnitCost, RefType: RefPurchaseReceipt, RefID: r.s.ID, OccurredAt: r.s.ReceivedAt, CreatedBy: r.s.CreatedBy,
		})
	}
	return out, nil
}
