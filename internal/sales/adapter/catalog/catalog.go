// Package catalog implements sales' ProductInfo port with the catalog
// context's app layer, on the caller's transaction (ADR-0004).
package catalog

import (
	"context"

	"github.com/google/uuid"

	catalogapp "familyshop-hub/internal/catalog/app"
	catalogdomain "familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/sales/app"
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
		out[s.ID] = product(s)
	}
	return out, nil
}

func product(s catalogdomain.ProductState) domain.Product {
	p := domain.Product{
		ID: s.ID, Name: s.Info.Name, Unit: s.Info.Unit, SellPrice: s.Info.SellPrice,
		Sellable: s.Status == catalogdomain.ProductStatusActive && s.Info.IsSellable,
		Tracking: tracking[s.StockTracking],
	}
	if s.Info.WarrantyMonths != nil { // only serial products of stores with serial.warranty have one
		p.WarrantyMonths = *s.Info.WarrantyMonths
	}
	return p
}

// Menu implements app.ProductInfo. Catalog returns only products on sale
// and marked sellable, serial ones included (M6).
func (p Products) Menu(ctx context.Context, householdID, storeID uuid.UUID) (app.Menu, error) {
	m, err := p.catalog.Menu(ctx, householdID, storeID)
	if err != nil {
		return app.Menu{}, err
	}
	out := app.Menu{Categories: make([]app.MenuCategory, 0, len(m.Categories)), Products: make([]app.MenuProduct, 0, len(m.Products))}
	for _, c := range m.Categories {
		out.Categories = append(out.Categories, app.MenuCategory{ID: c.ID, Name: c.Name})
	}
	for _, s := range m.Products {
		out.Products = append(out.Products, app.MenuProduct{Product: product(s), CategoryID: s.Info.CategoryID})
	}
	return out, nil
}

// MarkHaveTransactions implements app.ProductInfo.
func (p Products) MarkHaveTransactions(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error {
	return p.catalog.MarkHaveTransactions(ctx, householdID, storeID, ids)
}
