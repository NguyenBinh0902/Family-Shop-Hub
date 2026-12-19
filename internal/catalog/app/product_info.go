package app

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/catalog/domain"
)

// ProductInfo serves other contexts inside their own transaction, like
// setup's StoreInfo: main.go builds it from the same transaction as their
// repositories (ADR-0004). Inventory uses it to check the products of a
// receipt and to mark them as having transactions (BR-06); sales also to
// show the till its menu.
type ProductInfo struct {
	products   ProductRepository
	categories CategoryRepository
}

// NewProductInfo returns a ProductInfo over the products and categories of
// one transaction.
func NewProductInfo(products ProductRepository, categories CategoryRepository) ProductInfo {
	return ProductInfo{products: products, categories: categories}
}

// Menu is what a store sells: its categories in display order and its
// products on sale and marked sellable, by name.
type Menu struct {
	Categories []Category
	Products   []domain.ProductState
}

// Menu returns the store's menu for the till (M4 plan Q17).
func (pi ProductInfo) Menu(ctx context.Context, householdID, storeID uuid.UUID) (Menu, error) {
	categories, err := pi.categories.List(ctx, householdID, storeID)
	if err != nil {
		return Menu{}, err
	}
	active, sellable := domain.ProductStatusActive, true
	products, err := pi.products.List(ctx, householdID, storeID, ProductFilter{Status: &active, IsSellable: &sellable})
	if err != nil {
		return Menu{}, err
	}
	m := Menu{Categories: categories, Products: make([]domain.ProductState, 0, len(products))}
	for _, p := range products {
		m.Products = append(m.Products, p.State())
	}
	return m, nil
}

// Products returns the products of the store among ids. An id of another
// store, or of no product, is simply absent from the result.
func (pi ProductInfo) Products(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) ([]domain.ProductState, error) {
	products, err := pi.products.GetMany(ctx, householdID, storeID, ids)
	out := make([]domain.ProductState, 0, len(products))
	for _, p := range products {
		out = append(out, p.State())
	}
	return out, err
}

// MarkHaveTransactions records that the products took part in a stock or
// sales transaction, after which they can no longer be deleted (BR-06) and
// their unit is locked (Q9).
func (pi ProductInfo) MarkHaveTransactions(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error {
	return pi.products.MarkHaveTransactions(ctx, householdID, storeID, ids)
}
