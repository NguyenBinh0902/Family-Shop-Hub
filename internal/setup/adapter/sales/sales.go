// Package sales implements setup's OpenOrders port with the sales context's
// app layer, on the caller's transaction (ADR-0004).
package sales

import (
	"context"

	"github.com/google/uuid"

	salesapp "familyshop-hub/internal/sales/app"
)

// OpenOrders adapts sales' OpenOrderCounter.
type OpenOrders struct{ sales salesapp.OpenOrderCounter }

// New returns an OpenOrders.
func New(sales salesapp.OpenOrderCounter) OpenOrders { return OpenOrders{sales} }

// Count implements app.OpenOrders.
func (o OpenOrders) Count(ctx context.Context, householdID, storeID uuid.UUID) (int, error) {
	return o.sales.Count(ctx, householdID, storeID)
}
