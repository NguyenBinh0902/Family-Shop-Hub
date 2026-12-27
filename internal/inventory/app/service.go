// Package app holds the inventory use cases: suppliers, purchase receipts
// (UC-12), stock counts (UC-14) and the stock list (UC-15).
package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// Service implements the inventory use cases.
type Service struct {
	tx    TxRunner
	clock kernel.Clock
}

// Deps are the dependencies of a Service.
type Deps struct {
	Tx    TxRunner
	Clock kernel.Clock
}

// NewService returns a Service.
func NewService(d Deps) *Service { return &Service{tx: d.Tx, clock: d.Clock} }

func require(scope tenant.Scope, perm permission.Permission) error {
	if scope.StoreID == uuid.Nil || !permission.Can(scope, perm) {
		return tenant.ErrForbidden
	}
	return nil
}

// notFound turns a repository's ErrNotFound into the business error shown to
// the user; other errors pass through.
func notFound(err, business error) error {
	if errors.Is(err, ErrNotFound) {
		return business
	}
	return err
}

// quantityStore loads the scope's store and refuses one without quantity
// stock: the operation does not exist there (Q8).
func quantityStore(ctx context.Context, r Repos, scope tenant.Scope) (Store, error) {
	return capableStore(ctx, r, scope, func(st Store) bool { return st.QuantityStock })
}

// stockStore loads the scope's store and refuses one that keeps no stock at
// all: receipts take quantity and serial goods (UC-12, UC-13).
func stockStore(ctx context.Context, r Repos, scope tenant.Scope) (Store, error) {
	return capableStore(ctx, r, scope, func(st Store) bool { return st.QuantityStock || st.SerialStock })
}

func capableStore(ctx context.Context, r Repos, scope tenant.Scope, capable func(Store) bool) (Store, error) {
	st, err := r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return Store{}, err
	}
	if !capable(st) {
		return Store{}, domain.ErrCapabilityMissing
	}
	return st, nil
}

// checkDocumentID refuses a document id the client did not generate as a
// UUID v7: lists of documents are ordered and paged by id, which works
// because v7 ids grow with time (backend-go.md §8).
func checkDocumentID(id uuid.UUID) error {
	if id.Version() != 7 {
		return kernel.NewValidationError(kernel.FieldError{Field: "id", Message: "Mã chứng từ phải là UUID v7"})
	}
	return nil
}

// Page sizes of history lists (backend-go.md §8).
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Page is one page of a history list, newest first. NextCursor is nil on
// the last page.
type Page[T any] struct {
	Items      []T
	NextCursor *uuid.UUID
}

// pageLimit checks a requested page size; 0 means DefaultPageSize.
func pageLimit(limit int) (int, error) {
	if limit == 0 {
		return DefaultPageSize, nil
	}
	if limit < 1 || limit > MaxPageSize {
		return 0, kernel.NewValidationError(kernel.FieldError{Field: "limit", Message: fmt.Sprintf("Từ 1 đến %d", MaxPageSize)})
	}
	return limit, nil
}

// cutPage makes a page from up to limit+1 items: the extra one only tells
// that another page exists, and the last kept item's id is its cursor.
func cutPage[T any](items []T, limit int, id func(T) uuid.UUID) Page[T] {
	if len(items) <= limit {
		return Page[T]{Items: items}
	}
	items = items[:limit]
	next := id(items[limit-1])
	return Page[T]{Items: items, NextCursor: &next}
}
