package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

const maxCountLines = 1000

// CountLineInput is one counted product. ExpectedSystem is the stock the
// user saw when the count was opened (Q6 of the M3 plan).
type CountLineInput struct {
	ProductID      uuid.UUID
	Counted        string
	ExpectedSystem string
}

// CountLine is a confirmed line: SystemQty is the stock at confirmation.
type CountLine struct {
	ProductID  uuid.UUID
	SystemQty  kernel.Quantity
	CountedQty kernel.Quantity
	Delta      kernel.Quantity
}

// CountState is the stored form of a StockCount.
type CountState struct {
	ID          uuid.UUID // chosen by the client, so a resend finds it (Q7)
	HouseholdID uuid.UUID
	StoreID     uuid.UUID
	CountedAt   time.Time
	CreatedBy   uuid.UUID
	Reason      string
	Lines       []CountLine
}

// StockCount records a physical count and the adjustments it made (UC-14).
type StockCount struct{ s CountState }

type countDraftLine struct {
	productID       uuid.UUID
	counted, expect kernel.Quantity
}

// CountDraft is a validated count form, not yet compared with the stock.
type CountDraft struct {
	id, householdID, storeID, createdBy uuid.UUID
	reason                              string
	lines                               []countDraftLine
}

// NewCountDraft validates a count form: a reason is required (BR-26),
// counts are not negative (UC-14), each product appears once.
func NewCountDraft(id, householdID, storeID, createdBy uuid.UUID, reason string, lines []CountLineInput) (CountDraft, error) {
	var f fieldErrors
	d := CountDraft{id: id, householdID: householdID, storeID: storeID, createdBy: createdBy,
		reason: f.text("reason", reason, 1, 500)}
	switch {
	case len(lines) == 0:
		f.add("lines", "Phiếu kiểm kê cần ít nhất một sản phẩm")
	case len(lines) > maxCountLines:
		f.add("lines", fmt.Sprintf("Một phiếu tối đa %d sản phẩm", maxCountLines))
	}
	seen := map[uuid.UUID]bool{}
	for i, l := range lines {
		field := fmt.Sprintf("lines[%d].", i)
		if seen[l.ProductID] {
			f.add(field+"productId", "Sản phẩm đã có ở dòng khác")
		}
		seen[l.ProductID] = true
		line := countDraftLine{productID: l.ProductID}
		var err error
		if line.counted, err = kernel.ParseQuantity(l.Counted); err != nil {
			f.add(field+"countedQty", "Số lượng tối đa 3 chữ số thập phân")
		} else if line.counted < 0 {
			f.add(field+"countedQty", "Số đếm không được âm")
		}
		if line.expect, err = kernel.ParseQuantity(l.ExpectedSystem); err != nil {
			f.add(field+"expectedSystemQty", "Số lượng tối đa 3 chữ số thập phân")
		}
		d.lines = append(d.lines, line)
	}
	if err := f.err(); err != nil {
		return CountDraft{}, err
	}
	return d, nil
}

// ID is the count's id, chosen by the client (Q7).
func (d CountDraft) ID() uuid.UUID { return d.id }

// ProductIDs lists the counted products in form order.
func (d CountDraft) ProductIDs() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(d.lines))
	for _, l := range d.lines {
		ids = append(ids, l.productID)
	}
	return ids
}

// Confirm compares the draft with the current, locked stock levels. If any
// stock moved since the count was opened it changes nothing and returns
// ErrStockChanged naming each such line with its current stock, so the user
// sees the change before confirming again (UC-14). Otherwise it sets every
// level to its count and returns the count with one ADJUSTMENT movement per
// line that differs, costed at the current average (0 when there is none,
// Q21). Lines that match are kept on the count without a movement.
func (d CountDraft) Confirm(levels map[uuid.UUID]*StockLevel, now time.Time) (StockCount, []Movement, error) {
	var changed []kernel.FieldError
	for i, l := range d.lines {
		level, ok := levels[l.productID]
		if !ok {
			return StockCount{}, nil, fmt.Errorf("inventory: no stock level for product %s", l.productID)
		}
		if level.OnHand != l.expect {
			changed = append(changed, kernel.FieldError{
				Field:   fmt.Sprintf("lines[%d].expectedSystemQty", i),
				Message: "Tồn hiện tại: " + level.OnHand.String(),
			})
		}
	}
	if len(changed) > 0 {
		return StockCount{}, nil, ErrStockChanged.WithFields(changed...)
	}

	c := CountState{ID: d.id, HouseholdID: d.householdID, StoreID: d.storeID, CountedAt: now, CreatedBy: d.createdBy, Reason: d.reason}
	var moves []Movement
	for _, l := range d.lines {
		level := levels[l.productID]
		system := level.OnHand
		delta := level.AdjustTo(l.counted)
		c.Lines = append(c.Lines, CountLine{ProductID: l.productID, SystemQty: system, CountedQty: l.counted, Delta: delta})
		if delta == 0 {
			continue
		}
		var cost kernel.Money
		if level.AvgCost != nil {
			cost = *level.AvgCost
		}
		moves = append(moves, Movement{
			ID: kernel.NewID(), ProductID: l.productID, Type: MovementAdjustment, QuantityDelta: delta,
			UnitCost: cost, RefType: RefStockCount, RefID: d.id, OccurredAt: now, CreatedBy: d.createdBy,
		})
	}
	return StockCount{c}, moves, nil
}

// RestoreStockCount rebuilds a stored count.
func RestoreStockCount(s CountState) StockCount { return StockCount{s} }

// State returns the stored form.
func (c StockCount) State() CountState { return c.s }
