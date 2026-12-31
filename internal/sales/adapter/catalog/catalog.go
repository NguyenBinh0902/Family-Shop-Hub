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
	groups, err := p.catalog.OptionGroups(ctx, householdID, storeID, ids)
	if err != nil {
		return nil, err
	}
	recipes, err := p.catalog.Recipes(ctx, householdID, storeID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]domain.Product, len(states))
	for _, s := range states {
		prod := product(s, groups[s.ID])
		prod.Recipe = ingredients(recipes[s.ID])
		out[s.ID] = prod
	}
	return out, nil
}

func ingredients(in []catalogdomain.Ingredient) []domain.Ingredient {
	if len(in) == 0 {
		return nil
	}
	out := make([]domain.Ingredient, 0, len(in))
	for _, i := range in {
		out = append(out, domain.Ingredient{ProductID: i.ProductID, Quantity: i.Quantity})
	}
	return out
}

// OptionIngredients implements app.ProductInfo.
func (p Products) OptionIngredients(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID][]domain.Ingredient, error) {
	m, err := p.catalog.OptionIngredients(ctx, householdID, storeID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID][]domain.Ingredient, len(m))
	for id, in := range m {
		out[id] = ingredients(in)
	}
	return out, nil
}

func product(s catalogdomain.ProductState, groups []catalogdomain.OptionGroup) domain.Product {
	p := domain.Product{
		ID: s.ID, Name: s.Info.Name, Unit: s.Info.Unit, SellPrice: s.Info.SellPrice,
		Sellable: s.Status == catalogdomain.ProductStatusActive && s.Info.IsSellable,
		Tracking: tracking[s.StockTracking], OptionGroups: optionGroups(groups),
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
	ids := make([]uuid.UUID, 0, len(m.Products))
	for _, s := range m.Products {
		ids = append(ids, s.ID)
	}
	groups, err := p.catalog.OptionGroups(ctx, householdID, storeID, ids)
	if err != nil {
		return app.Menu{}, err
	}
	for _, s := range m.Products {
		out.Products = append(out.Products, app.MenuProduct{Product: product(s, groups[s.ID]), CategoryID: s.Info.CategoryID})
	}
	return out, nil
}

// optionGroups translates catalog's active groups, which hold only their
// active options here, into what an order line is checked against.
func optionGroups(groups []catalogdomain.OptionGroup) []domain.OptionGroup {
	if len(groups) == 0 {
		return nil
	}
	out := make([]domain.OptionGroup, 0, len(groups))
	for _, g := range groups {
		og := domain.OptionGroup{ID: g.ID, Name: g.Name, Multi: g.Selection == catalogdomain.SelectionMulti, Required: g.Required}
		if g.MaxSelect != nil {
			og.MaxSelect = *g.MaxSelect
		}
		for _, o := range g.Options {
			og.Options = append(og.Options, domain.Option{ID: o.ID, Name: o.Name, PriceDelta: o.PriceDelta})
		}
		out = append(out, og)
	}
	return out
}

// MarkOptionsUsed implements app.ProductInfo.
func (p Products) MarkOptionsUsed(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error {
	return p.catalog.MarkOptionsUsed(ctx, householdID, storeID, ids)
}

// MarkHaveTransactions implements app.ProductInfo.
func (p Products) MarkHaveTransactions(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error {
	return p.catalog.MarkHaveTransactions(ctx, householdID, storeID, ids)
}
