package app

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/catalog/domain"
)

// ProductInfo serves other contexts inside their own transaction, like
// setup's StoreInfo: main.go builds it from the same transaction as their
// repositories (ADR-0004). Inventory uses it to check the products of a
// receipt and to mark them as having transactions (BR-06).
type ProductInfo struct{ products ProductRepository }

// NewProductInfo returns a ProductInfo over the products of one transaction.
func NewProductInfo(products ProductRepository) ProductInfo { return ProductInfo{products} }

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
