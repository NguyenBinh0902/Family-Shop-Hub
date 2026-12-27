// Package catalog implements inventory's ProductCatalog port with the
// catalog context's app layer, on the caller's transaction (ADR-0004).
package catalog

import (
	"context"

	"github.com/google/uuid"

	catalogapp "familyshop-hub/internal/catalog/app"
	catalogdomain "familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/inventory/app"
)

// Products adapts catalog's ProductInfo.
type Products struct{ catalog catalogapp.ProductInfo }

// New returns a Products.
func New(catalog catalogapp.ProductInfo) Products { return Products{catalog} }

// Products implements app.ProductCatalog.
func (p Products) Products(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]app.Product, error) {
	states, err := p.catalog.Products(ctx, householdID, storeID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]app.Product, len(states))
	for _, s := range states {
		out[s.ID] = app.Product{ID: s.ID, Name: s.Info.Name, Unit: s.Info.Unit,
			QuantityStock: s.StockTracking == catalogdomain.StockTrackingQuantity,
			SerialStock:   s.StockTracking == catalogdomain.StockTrackingSerial}
	}
	return out, nil
}

// MarkHaveTransactions implements app.ProductCatalog.
func (p Products) MarkHaveTransactions(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error {
	return p.catalog.MarkHaveTransactions(ctx, householdID, storeID, ids)
}
