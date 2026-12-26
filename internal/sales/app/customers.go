package app

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// CustomerOrders lists a customer's orders at the scope's store, newest
// first (UC-23). Staff see every one here but open only those they made
// (M5 plan Q8, M4 plan Q2).
func (s *Service) CustomerOrders(ctx context.Context, scope tenant.Scope, customerID uuid.UUID, cursor *uuid.UUID, limit int) (Page[OrderView], error) {
	if err := require(scope, permission.CustomerHistoryStore); err != nil {
		return Page[OrderView]{}, err
	}
	limit, err := pageLimit(limit)
	if err != nil {
		return Page[OrderView]{}, err
	}
	var items []OrderView
	err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := posStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		items, err = r.Orders.ListByCustomer(ctx, scope.HouseholdID, scope.StoreID, customerID, cursor, limit+1)
		return err
	})
	if err != nil {
		return Page[OrderView]{}, err
	}
	return cutPage(items, limit, func(v OrderView) uuid.UUID { return v.ID }), nil
}

// CustomerHistory lets the customer context read what a customer bought,
// inside its own transaction: main.go builds it from the same transaction
// (ADR-0004).
type CustomerHistory struct{ orders OrderRepository }

// NewCustomerHistory returns a CustomerHistory over the orders of one
// transaction.
func NewCustomerHistory(orders OrderRepository) CustomerHistory { return CustomerHistory{orders} }

// Purchases sums a customer's completed orders per store; storeID limits
// it to one store.
func (h CustomerHistory) Purchases(ctx context.Context, householdID, customerID uuid.UUID, storeID *uuid.UUID) (map[uuid.UUID]Purchase, error) {
	return h.orders.Purchases(ctx, householdID, customerID, storeID)
}
