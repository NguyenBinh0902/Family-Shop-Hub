// Package sales implements the customer context's Purchases port with the
// sales context's app layer, on the caller's transaction (ADR-0004).
package sales

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/customer/app"
	salesapp "familyshop-hub/internal/sales/app"
)

// Purchases adapts sales' CustomerHistory.
type Purchases struct{ sales salesapp.CustomerHistory }

// New returns a Purchases.
func New(sales salesapp.CustomerHistory) Purchases { return Purchases{sales} }

// ByStore implements app.Purchases.
func (p Purchases) ByStore(ctx context.Context, householdID, customerID uuid.UUID, storeID *uuid.UUID) (map[uuid.UUID]app.Purchase, error) {
	bought, err := p.sales.Purchases(ctx, householdID, customerID, storeID)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]app.Purchase, len(bought))
	for id, b := range bought {
		out[id] = app.Purchase{OrderCount: b.OrderCount, Total: b.Total}
	}
	return out, nil
}
