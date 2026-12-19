package domain

import (
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// ReversalLine undoes one order line: the quantity goes back to stock at the
// cost it left with (BR-10), the amount comes off revenue.
type ReversalLine struct {
	LineNo   int
	Quantity kernel.Quantity
	Amount   kernel.Money
	UnitCost kernel.Money
}

// ReversalState is the stored form of a Reversal.
type ReversalState struct {
	ID, HouseholdID, StoreID, OrderID uuid.UUID
	Reason                            string
	Total                             kernel.Money
	CreatedBy                         uuid.UUID
	CreatedAt                         time.Time
	Lines                             []ReversalLine
}

// Reversal is the negative of an order, recorded on the day of the
// cancellation (BR-29). It is never changed either.
type Reversal struct{ s ReversalState }

// RestoreReversal rebuilds a stored reversal.
func RestoreReversal(s ReversalState) Reversal { return Reversal{s} }

// State returns the stored form.
func (r Reversal) State() ReversalState { return r.s }

// Cancel cancels a completed order (UC-20, BR-15): it returns the order as
// cancelled and the reversal to record. The MVP reverses every line in
// full; the reversal is kept line by line for partial returns later.
func (o Order) Cancel(reversalID, by uuid.UUID, reason string, at time.Time) (Order, Reversal, error) {
	var f fieldErrors
	reason = f.text("reason", reason, 1, 500)
	if err := f.err(); err != nil {
		return Order{}, Reversal{}, err
	}
	if o.s.Status != StatusCompleted {
		return Order{}, Reversal{}, ErrOrderNotCompleted
	}
	r := ReversalState{
		ID: reversalID, HouseholdID: o.s.HouseholdID, StoreID: o.s.StoreID, OrderID: o.s.ID,
		Reason: reason, Total: o.s.Total, CreatedBy: by, CreatedAt: at,
		Lines: make([]ReversalLine, len(o.s.Lines)),
	}
	for i, l := range o.s.Lines {
		r.Lines[i] = ReversalLine{LineNo: l.LineNo, Quantity: l.Quantity, Amount: l.LineTotal, UnitCost: l.UnitCost}
	}
	c := o.s
	c.Status, c.CancelledAt, c.ReversalID = StatusCancelled, &at, &reversalID
	return Order{c}, Reversal{r}, nil
}
