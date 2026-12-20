package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// ReceivableStatus is where a debt stands. The zero value is invalid.
type ReceivableStatus int

// Receivable statuses.
const (
	ReceivableUnknown ReceivableStatus = iota
	ReceivableOpen
	ReceivablePaid   // collected in full
	ReceivableVoided // its order was cancelled before anything was collected
)

// Receivable is what a customer owes for one order sold on credit (M5 plan
// Q1). It belongs to the store that sold (BR-21) and only goes down.
type Receivable struct {
	ID          uuid.UUID
	HouseholdID uuid.UUID
	StoreID     uuid.UUID
	CustomerID  uuid.UUID
	OrderID     uuid.UUID
	OrderNumber string
	Original    kernel.Money
	Remaining   kernel.Money
	Status      ReceivableStatus
	CreatedAt   time.Time
	ClosedAt    *time.Time
}

// OrderRef names the order a debt comes from.
type OrderRef struct {
	HouseholdID uuid.UUID
	StoreID     uuid.UUID
	OrderID     uuid.UUID
	Number      string
}

// OpenReceivable records the debt of an order. Sales calls it with the sum
// of the order's DEBT payments, which it has already checked, so a bad
// amount is a plain error.
func OpenReceivable(id uuid.UUID, order OrderRef, customerID uuid.UUID, amount kernel.Money, now time.Time) (Receivable, error) {
	if amount <= 0 {
		return Receivable{}, fmt.Errorf("customer: debt amount %d is not positive", amount)
	}
	return Receivable{
		ID: id, HouseholdID: order.HouseholdID, StoreID: order.StoreID, CustomerID: customerID, OrderID: order.OrderID,
		OrderNumber: order.Number, Original: amount, Remaining: amount, Status: ReceivableOpen, CreatedAt: now,
	}, nil
}

// Void closes the debt of a cancelled order. Once part of it was collected
// the order may not be cancelled (UC-20, M5 plan Q9).
func (r *Receivable) Void(now time.Time) error {
	if r.Status != ReceivableOpen || r.Remaining != r.Original {
		return ErrDebtCollected
	}
	r.Status, r.ClosedAt = ReceivableVoided, &now
	return nil
}

// pay lowers the debt by amount, at most what is left, and closes it at
// zero.
func (r *Receivable) pay(amount kernel.Money, now time.Time) {
	r.Remaining -= amount
	if r.Remaining == 0 {
		r.Status, r.ClosedAt = ReceivablePaid, &now
	}
}
