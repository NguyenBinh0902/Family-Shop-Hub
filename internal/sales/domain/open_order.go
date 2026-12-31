package domain

import (
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// OpenLine is a line of an open order: what was ordered, priced when it
// was saved (M7 plan Q11). It becomes an order line when the order is
// paid.
type OpenLine struct {
	LineNo      int
	ProductID   uuid.UUID
	ProductName string
	Unit        string
	Quantity    kernel.Quantity
	UnitPrice   kernel.Money // with its options (BR-16)
	Options     []LineOption
}

// OpenLineInput is a line of a table order as the till sends it. LineNo
// names a saved line kept as it was priced, with a new quantity; without
// it the line is new and priced now like a line of the till (Q1).
type OpenLineInput struct {
	LineNo    *int
	ProductID uuid.UUID
	Quantity  string
	UnitPrice int64
	OptionIDs []uuid.UUID
}

// OpenOrderState is the stored form of an OpenOrder.
type OpenOrderState struct {
	ID, HouseholdID, StoreID uuid.UUID
	TableID                  *uuid.UUID // nil for an order split off to be paid (Q4)
	CustomerID               *uuid.UUID
	Note                     string
	Version                  int // +1 on every change (optimistic locking)
	CreatedBy                uuid.UUID
	CreatedAt, UpdatedAt     time.Time
	Lines                    []OpenLine
}

// OpenOrder is an order still being taken at a table (UC-17). It changes
// freely and is neither revenue nor stock until paid (BR-35); paying it
// makes the sales order of the same id (ADR-0006).
type OpenOrder struct{ s OpenOrderState }

// NewOpenOrder opens an empty order, at a table or not.
func NewOpenOrder(id, householdID, storeID uuid.UUID, tableID *uuid.UUID, by uuid.UUID, at time.Time) OpenOrder {
	return OpenOrder{OpenOrderState{ID: id, HouseholdID: householdID, StoreID: storeID, TableID: tableID,
		Version: 1, CreatedBy: by, CreatedAt: at, UpdatedAt: at}}
}

// RestoreOpenOrder rebuilds a stored open order.
func RestoreOpenOrder(s OpenOrderState) OpenOrder { return OpenOrder{s} }

// State returns the stored form.
func (o OpenOrder) State() OpenOrderState { return o.s }

// CheckVersion refuses a change made to another version than the one
// stored: someone else changed the order first (UC-17).
func (o OpenOrder) CheckVersion(version int) error {
	if version != o.s.Version {
		return ErrVersionConflict
	}
	return nil
}

// OpenOrderChange is what saving a table order sets.
type OpenOrderChange struct {
	Lines      []OpenLine // from PriceOpenLines
	CustomerID *uuid.UUID
	Note       string
}

// OpenTableOrder opens an order at table tableID with what was ordered so
// far (UC-17): its first version.
func OpenTableOrder(id, householdID, storeID, tableID, by uuid.UUID, at time.Time, c OpenOrderChange) (OpenOrder, error) {
	o := NewOpenOrder(id, householdID, storeID, &tableID, by, at)
	if err := o.set(c); err != nil {
		return OpenOrder{}, err
	}
	return o, nil
}

// Update replaces the order's lines, customer and note (BR-35).
func (o *OpenOrder) Update(c OpenOrderChange, at time.Time) error {
	if err := o.set(c); err != nil {
		return err
	}
	o.touch(at)
	return nil
}

func (o *OpenOrder) set(c OpenOrderChange) error {
	var f fieldErrors
	note := f.text("note", c.Note, 0, 500)
	if err := f.err(); err != nil {
		return err
	}
	o.s.Lines, o.s.CustomerID, o.s.Note = numbered(c.Lines), c.CustomerID, note
	return nil
}

// OptionIDs returns the options of every line, for marking them used (M7
// plan Q5: used once on an open order).
func (s OpenOrderState) OptionIDs() []uuid.UUID {
	var ids []uuid.UUID
	for _, l := range s.Lines {
		ids = append(ids, optionIDs(l.Options)...)
	}
	return ids
}

// Total is what the order comes to so far, before any discount.
func (s OpenOrderState) Total() kernel.Money {
	var t kernel.Money
	for _, l := range s.Lines {
		t += l.Total() // each line is checked to fit (Q11); 200 of them fit too
	}
	return t
}

// Total is the line's amount, rounded half up (BR-33).
func (l OpenLine) Total() kernel.Money {
	t, _ := l.Quantity.MulMoney(l.UnitPrice) // checked when the line was priced
	return t
}

// MoveTo moves the order to another table, which the caller has checked
// is free (UC-17).
func (o *OpenOrder) MoveTo(tableID uuid.UUID, at time.Time) error {
	if o.s.TableID != nil && *o.s.TableID == tableID {
		return kernel.NewValidationError(kernel.FieldError{Field: "tableId", Message: "Đơn đang ở bàn này"})
	}
	o.s.TableID = &tableID
	o.touch(at)
	return nil
}

// Absorb merges src into the order (UC-17): src's lines come after the
// order's, and its customer and note fill in what the order lacks. The
// caller deletes src.
func (o *OpenOrder) Absorb(src OpenOrder, at time.Time) error {
	if src.s.ID == o.s.ID {
		return kernel.NewValidationError(kernel.FieldError{Field: "sourceOrderId", Message: "Không gộp đơn vào chính nó"})
	}
	if len(o.s.Lines)+len(src.s.Lines) > maxOrderLines {
		return kernel.NewValidationError(kernel.FieldError{Field: "sourceOrderId",
			Message: fmt.Sprintf("Gộp lại quá %d dòng", maxOrderLines)})
	}
	o.s.Lines = numbered(append(slices.Clone(o.s.Lines), src.s.Lines...))
	if o.s.CustomerID == nil {
		o.s.CustomerID = src.s.CustomerID
	}
	if o.s.Note == "" {
		o.s.Note = src.s.Note
	}
	o.touch(at)
	return nil
}

// SplitPart is how much of a line goes to the split-off order.
type SplitPart struct {
	LineNo   int
	Quantity string // decimal text of a Quantity
}

// SplitOff moves parts of the order's lines to a new open order of id,
// without a table, to be paid on its own (UC-17, M7 plan Q4). What stays
// must not be nothing: the whole order is paid as it is.
func (o *OpenOrder) SplitOff(id uuid.UUID, parts []SplitPart, by uuid.UUID, at time.Time) (OpenOrder, error) {
	var f fieldErrors
	if len(parts) == 0 {
		f.add("lines", "Hãy chọn món cần tách")
	}
	left := slices.Clone(o.s.Lines)
	var moved []OpenLine
	seen := map[int]bool{}
	for i, p := range parts {
		field := fmt.Sprintf("lines[%d].", i)
		j := slices.IndexFunc(left, func(l OpenLine) bool { return l.LineNo == p.LineNo })
		if j < 0 || seen[p.LineNo] {
			f.add(field+"lineNo", "Dòng không còn trong đơn")
			continue
		}
		seen[p.LineNo] = true
		q, err := kernel.ParseQuantity(p.Quantity)
		switch {
		case err != nil:
			f.add(field+"quantity", "Số lượng tối đa 3 chữ số thập phân")
			continue
		case q <= 0 || q > left[j].Quantity:
			f.add(field+"quantity", "Tách từ 0 đến "+left[j].Quantity.String())
			continue
		}
		part := left[j]
		part.Quantity = q
		moved = append(moved, part)
		left[j].Quantity -= q
	}
	if err := f.err(); err != nil {
		return OpenOrder{}, err
	}
	left = slices.DeleteFunc(left, func(l OpenLine) bool { return l.Quantity == 0 })
	if len(left) == 0 {
		return OpenOrder{}, kernel.NewValidationError(kernel.FieldError{Field: "lines",
			Message: "Tách hết thì hãy thanh toán luôn đơn này"})
	}
	o.s.Lines = numbered(left)
	o.touch(at)
	split := NewOpenOrder(id, o.s.HouseholdID, o.s.StoreID, nil, by, at)
	split.s.CustomerID = o.s.CustomerID
	split.s.Lines = numbered(moved)
	return split, nil
}

// Draft is the order that pays this one (UC-17): its saved lines under its
// id, with the discount, payments and customer of in (BR-35).
func (o OpenOrder) Draft(in OrderInput) (OrderDraft, error) {
	return NewSavedOrderDraft(o.s.ID, in, o.s.Lines)
}

func (o *OpenOrder) touch(at time.Time) {
	o.s.Version++
	o.s.UpdatedAt = at
}

// numbered returns the lines numbered from 1 in their order.
func numbered(lines []OpenLine) []OpenLine {
	out := slices.Clone(lines)
	for i := range out {
		out[i].LineNo = i + 1
	}
	return out
}

// PriceOpenLines checks the lines of a table order (UC-17, M7 plan Q11). A
// line naming a saved line keeps the product, options and price it was
// saved with, at a new quantity, even if the product is no longer sold; a
// new line is priced now against products, like a line of the till, and a
// moved price is PRICE_CHANGED. Table orders sell no serial goods.
func PriceOpenLines(in []OpenLineInput, saved []OpenLine, products map[uuid.UUID]Product) ([]OpenLine, error) {
	var f fieldErrors
	var moved []kernel.FieldError
	if len(in) > maxOrderLines {
		f.add("lines", fmt.Sprintf("Một đơn tối đa %d dòng", maxOrderLines))
	}
	kept := map[int]bool{}
	out := make([]OpenLine, 0, len(in))
	for i, l := range in {
		field := fmt.Sprintf("lines[%d].", i)
		ids := checkOptionIDs(&f, field, l.OptionIDs)
		q, err := kernel.ParseQuantity(l.Quantity)
		switch {
		case err != nil:
			f.add(field+"quantity", "Số lượng tối đa 3 chữ số thập phân")
			continue
		case q <= 0:
			f.add(field+"quantity", "Số lượng phải lớn hơn 0")
			continue
		}
		if l.LineNo != nil {
			j := slices.IndexFunc(saved, func(s OpenLine) bool { return s.LineNo == *l.LineNo })
			if j < 0 || kept[*l.LineNo] || saved[j].ProductID != l.ProductID ||
				lineKey(DraftLine{ProductID: l.ProductID, OptionIDs: optionIDs(saved[j].Options)}) !=
					lineKey(DraftLine{ProductID: l.ProductID, OptionIDs: ids}) {
				f.add(field+"lineNo", "Dòng không còn trong đơn")
				continue
			}
			kept[*l.LineNo] = true
			line := saved[j]
			line.Quantity = q
			if total, err := q.MulMoney(line.UnitPrice); err != nil || total > maxAmount {
				f.add(field+"quantity", "Thành tiền quá lớn")
				continue
			}
			out = append(out, line)
			continue
		}
		prod, ok := products[l.ProductID]
		if ok && prod.Tracking == TrackingSerial {
			f.add(field+"productId", "Đơn theo bàn không bán hàng có serial")
			continue
		}
		line, ok := priceLine(&f, &moved, field,
			DraftLine{ProductID: l.ProductID, Quantity: q, UnitPrice: kernel.Money(l.UnitPrice), OptionIDs: ids}, prod, ok)
		if !ok {
			continue
		}
		out = append(out, OpenLine{ProductID: line.ProductID, ProductName: line.ProductName, Unit: line.Unit,
			Quantity: line.Quantity, UnitPrice: line.UnitPrice, Options: line.Options})
	}
	if err := f.err(); err != nil {
		return nil, err
	}
	if moved != nil {
		return nil, ErrPriceChanged.WithFields(moved...)
	}
	return numbered(out), nil
}
