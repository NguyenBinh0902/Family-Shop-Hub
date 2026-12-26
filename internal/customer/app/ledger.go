package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/customer/domain"
	"familyshop-hub/internal/kernel"
)

// Ledger is what other contexts do with customers on their own transaction
// (ADR-0004): sales names the customer of an order, opens its debt and
// voids it when the order is cancelled.
type Ledger struct {
	customers   CustomerRepository
	receivables ReceivableRepository
	clock       kernel.Clock
}

// NewLedger returns a Ledger on the repositories of the caller's
// transaction.
func NewLedger(customers CustomerRepository, receivables ReceivableRepository, clock kernel.Clock) Ledger {
	return Ledger{customers: customers, receivables: receivables, clock: clock}
}

// Sale is an order sold to a customer.
type Sale struct {
	HouseholdID, StoreID, OrderID, CustomerID uuid.UUID
	Number                                    string
	Debt                                      kernel.Money // the sum of the order's DEBT payments
	At                                        time.Time
}

// Customer returns a customer of the household, or ErrNotFound.
func (l Ledger) Customer(ctx context.Context, householdID, id uuid.UUID) (domain.Customer, error) {
	return l.customers.Get(ctx, householdID, id)
}

// RecordSale marks the customer as having bought, so they are never
// deleted, and opens the order's debt when it has one (M5 plan Q1).
func (l Ledger) RecordSale(ctx context.Context, s Sale) error {
	if err := l.customers.MarkHasTransactions(ctx, s.HouseholdID, s.CustomerID); err != nil {
		return err
	}
	if s.Debt == 0 {
		return nil
	}
	debt, err := domain.OpenReceivable(kernel.NewID(), domain.OrderRef{
		HouseholdID: s.HouseholdID, StoreID: s.StoreID, OrderID: s.OrderID, Number: s.Number,
	}, s.CustomerID, s.Debt, s.At)
	if err != nil {
		return err
	}
	return l.receivables.Insert(ctx, debt)
}

// VoidSale voids the debt of a cancelled order; an order without one
// passes. The debt is locked first, so a collection running at the same
// time either finished before, and the order may not be cancelled, or
// waits and finds it voided (M5 plan Q9).
func (l Ledger) VoidSale(ctx context.Context, householdID, storeID, orderID uuid.UUID) error {
	debt, err := l.receivables.GetByOrderForUpdate(ctx, householdID, storeID, orderID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := debt.Void(l.clock.Now()); err != nil {
		return err
	}
	return l.receivables.Update(ctx, debt)
}
