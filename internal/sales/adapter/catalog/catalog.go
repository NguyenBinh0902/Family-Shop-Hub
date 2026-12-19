// Package catalog implements sales' ProductInfo port with the catalog
// context's app layer, on the caller's transaction (ADR-0004).
package catalog

import (
	"context"

	"github.com/google/uuid"

	catalogapp "familyshop-hub/internal/catalog/app"
	catalogdomain "familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/sales/domain"
)

// Products adapts catalog's ProductInfo.
type Products struct{ catalog catalogapp.ProductInfo }

// New returns a Products.
func New(catalog catalogapp.ProductInfo) Products { return Products{catalog} }

var tracking = map[catalogdomain.StockTracking]domain.StockTracking{
	catalogdomain.StockTrackingNone:     domain.TrackingNone,
	catalogdomain.StockTrackingQuantity: domain.TrackingQuantity,
	catalogdomain.StockTrackingSerial:   domain.TrackingSerial,
}

// Products implements app.ProductInfo. A product sells when it is on sale
// and marked sellable; an ingredient is not (Q9).
func (p Products) Products(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]domain.Product, error) {
	states, err := p.catalog.Products(ctx, householdID, storeID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]domain.Product, len(states))
	for _, s := range states {
		out[s.ID] = domain.Product{
			ID: s.ID, Name: s.Info.Name, Unit: s.Info.Unit, SellPrice: s.Info.SellPrice,
			Sellable: s.Status == catalogdomain.ProductStatusActive && s.Info.IsSellable,
			Tracking: tracking[s.StockTracking],
		}
	}
	return out, nil
}

// MarkHaveTransactions implements app.ProductInfo.
func (p Products) MarkHaveTransactions(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error {
	return p.catalog.MarkHaveTransactions(ctx, householdID, storeID, ids)
}
