// Package customer implements sales' Customers port with the customer
// context's Ledger, built on the order's transaction (ADR-0004).
package customer

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	customerapp "familyshop-hub/internal/customer/app"
	customerdomain "familyshop-hub/internal/customer/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/sales/app"
	"familyshop-hub/internal/sales/domain"
)

// Customers adapts the customer context's Ledger.
type Customers struct{ ledger customerapp.Ledger }

// New returns a Customers.
func New(ledger customerapp.Ledger) Customers { return Customers{ledger} }

// Customer implements app.Customers.
func (c Customers) Customer(ctx context.Context, householdID, id uuid.UUID) (domain.Customer, error) {
	cu, err := c.ledger.Customer(ctx, householdID, id)
	if errors.Is(err, customerapp.ErrNotFound) {
		return domain.Customer{}, fmt.Errorf("customer %s: %w", id, app.ErrNotFound)
	}
	if err != nil {
		return domain.Customer{}, err
	}
	return domain.Customer{ID: cu.ID, Name: cu.Name, Phone: cu.Phone}, nil
}

// RecordSale implements app.Customers.
func (c Customers) RecordSale(ctx context.Context, o domain.OrderState, debt kernel.Money) error {
	if o.Customer == nil {
		return fmt.Errorf("record sale of order %s: no customer", o.ID)
	}
	return c.ledger.RecordSale(ctx, customerapp.Sale{
		HouseholdID: o.HouseholdID, StoreID: o.StoreID, OrderID: o.ID, CustomerID: o.Customer.ID,
		Number: o.Number, Debt: debt, At: o.CreatedAt,
	})
}

// VoidSale implements app.Customers.
func (c Customers) VoidSale(ctx context.Context, householdID, storeID, orderID uuid.UUID) error {
	err := c.ledger.VoidSale(ctx, householdID, storeID, orderID)
	if errors.Is(err, customerdomain.ErrDebtCollected) {
		return domain.ErrDebtCollected
	}
	return err
}
