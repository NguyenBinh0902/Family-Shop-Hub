// Package inventory implements catalog's CostInfo port with inventory's
// StockService, on the caller's transaction (ADR-0004).
package inventory

import (
	"context"

	"github.com/google/uuid"

	inventoryapp "familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/tenant"
)

// Costs adapts inventory's StockService.
type Costs struct{ stock *inventoryapp.StockService }

// New returns a Costs.
func New(stock *inventoryapp.StockService) Costs { return Costs{stock} }

// AverageCosts implements app.CostInfo.
func (c Costs) AverageCosts(ctx context.Context, scope tenant.Scope, ids []uuid.UUID) (map[uuid.UUID]kernel.Money, error) {
	return c.stock.AverageCosts(ctx, scope, ids)
}
