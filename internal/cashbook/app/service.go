package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/cashbook/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// Service implements the cashbook use cases.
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

// require checks that the scope may keep the store's cash book (cash.entry:
// managers and owners, not staff).
func require(scope tenant.Scope) error {
	if scope.StoreID == uuid.Nil || !permission.Can(scope, permission.CashEntry) {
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

func checkDocumentID(id uuid.UUID) error {
	if id.Version() != 7 {
		return kernel.NewValidationError(kernel.FieldError{Field: "id", Message: "Mã phiếu phải là UUID v7"})
	}
	return nil
}

// cashStore loads the scope's store and refuses one without a cash book:
// the operation does not exist there.
func cashStore(ctx context.Context, r Repos, scope tenant.Scope) (Store, error) {
	st, err := r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return Store{}, err
	}
	if !st.Cashbook {
		return Store{}, domain.ErrCapabilityMissing
	}
	return st, nil
}

// writableStore is cashStore for a change: the store must accept one (BR-05).
func writableStore(ctx context.Context, r Repos, scope tenant.Scope) error {
	st, err := cashStore(ctx, r, scope)
	if err != nil {
		return err
	}
	return st.ReadOnly
}

// Page sizes of lists (backend-go.md §8).
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Page is one page of a list, newest first. NextCursor is nil on the last
// page.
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
		return 0, kernel.NewValidationError(kernel.FieldError{Field: "limit", Message: "Từ 1 đến 100"})
	}
	return limit, nil
}

// cutPage turns limit+1 fetched items into a page: the extra one only says
// there is more.
func cutPage[T any](items []T, limit int, id func(T) uuid.UUID) Page[T] {
	if len(items) <= limit {
		return Page[T]{Items: items}
	}
	items = items[:limit]
	next := id(items[limit-1])
	return Page[T]{Items: items, NextCursor: &next}
}
