// Package app holds the customer use cases: finding and adding customers
// (UC-22), their history and debts (UC-23) and collecting debts (UC-24),
// plus the debts sales opens and voids on the order's transaction.
package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"familyshop-hub/internal/customer/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// Service implements the customer use cases.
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

// customerStore loads the scope's store and refuses one without customers:
// the operation does not exist there.
func customerStore(ctx context.Context, r Repos, scope tenant.Scope) (Store, error) {
	st, err := r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return Store{}, err
	}
	if !st.Customers {
		return Store{}, domain.ErrCapabilityMissing
	}
	return st, nil
}

// Page sizes of lists (backend-go.md §8).
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Page is one page of a list. NextCursor is nil on the last page.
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
