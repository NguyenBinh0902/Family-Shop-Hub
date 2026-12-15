package domain

import (
	"errors"
	"math"

	"familyshop-hub/internal/kernel"
)

// StockLevel is the stock of one product in one store: the running sum of
// its movements and its weighted average cost (BR-09).
type StockLevel struct {
	OnHand kernel.Quantity // may be negative where selling without stock is allowed (BR-13)
	// AvgCost is nil until the product is first received with a cost
	// (BR-28): "no cost yet" differs from "cost 0".
	AvgCost *kernel.Money
}

// UnitCost returns round(lineTotal / q) per whole unit, the price per unit
// a receipt line shows. q is in thousandths and must be positive.
func UnitCost(q kernel.Quantity, lineTotal kernel.Money) (kernel.Money, error) {
	c, err := kernel.MulDivRound(int64(lineTotal), kernel.QuantityScale, int64(q))
	if err != nil {
		return 0, ErrStockOverflow
	}
	return kernel.Money(c), nil
}

// Receive adds q units bought for lineTotal and recomputes the average cost
// from the line total rather than from a rounded unit price, so that cheap
// units such as ml or g lose nothing before the division (Q17/18 of the M3
// plan, domain/inventory.md):
//
//	stock ≤ 0 or no cost yet: C = round(T / q)                      (BR-28)
//	otherwise:               C = round((Q × C + T) / (Q + q))       (BR-09, BR-33)
//
// With Q and q in thousandths the numerator is Q × C + 1000 × T.
func (s *StockLevel) Receive(q kernel.Quantity, lineTotal kernel.Money) error {
	if q <= 0 || lineTotal < 0 {
		panic("inventory: Receive needs a positive quantity and a non-negative total")
	}
	onHand, err := addQuantity(s.OnHand, q)
	if err != nil {
		return err
	}
	var cost kernel.Money
	// At zero stock both formulas agree; <= keeps the rule as written.
	if s.OnHand <= 0 || s.AvgCost == nil {
		if cost, err = UnitCost(q, lineTotal); err != nil {
			return err
		}
	} else {
		c, err := kernel.MulAddDivRound(int64(s.OnHand), int64(*s.AvgCost), kernel.QuantityScale, int64(lineTotal), int64(onHand))
		if errors.Is(err, kernel.ErrOverflow) {
			return ErrStockOverflow
		}
		cost = kernel.Money(c)
	}
	s.OnHand, s.AvgCost = onHand, &cost
	return nil
}

// AdjustTo sets the stock to a counted quantity and returns the difference
// (UC-14). The average cost does not change.
func (s *StockLevel) AdjustTo(counted kernel.Quantity) kernel.Quantity {
	delta := counted - s.OnHand
	s.OnHand = counted
	return delta
}

// Consume takes q units out for a sale (M4). Without enough stock it fails
// with BR-13 unless the store allows selling without stock. It returns the
// unit cost to snapshot on the order line (BR-10): the current average, or
// 0 with costMissing set for a product never received with a cost (BR-28).
// The average cost does not change.
func (s *StockLevel) Consume(q kernel.Quantity, allowNegative bool) (unitCost kernel.Money, costMissing bool, err error) {
	if q <= 0 {
		panic("inventory: Consume needs a positive quantity")
	}
	if !allowNegative && s.OnHand < q {
		return 0, false, ErrInsufficientStock
	}
	if int64(s.OnHand) < math.MinInt64+int64(q) {
		return 0, false, ErrStockOverflow
	}
	s.OnHand -= q
	if s.AvgCost == nil {
		return 0, true, nil
	}
	return *s.AvgCost, false, nil
}

// Restore puts back q units of a cancelled sale (BR-15). The movement uses
// the cost snapshot of the order line; the average cost does not change.
func (s *StockLevel) Restore(q kernel.Quantity) error {
	if q <= 0 {
		panic("inventory: Restore needs a positive quantity")
	}
	onHand, err := addQuantity(s.OnHand, q)
	if err != nil {
		return err
	}
	s.OnHand = onHand
	return nil
}

func addQuantity(a, b kernel.Quantity) (kernel.Quantity, error) {
	if b > 0 && a > math.MaxInt64-b {
		return 0, ErrStockOverflow
	}
	return a + b, nil
}
