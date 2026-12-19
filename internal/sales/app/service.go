// Package app holds the sales use cases: counter sales (UC-16), viewing an
// order (UC-21) and cancelling it (UC-20).
package app

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/sales/domain"
)

// Service implements the sales use cases.
type Service struct {
	tx       TxRunner
	clock    kernel.Clock
	invoices InvoiceIssuer
	logger   *slog.Logger
}

// Deps are the dependencies of a Service.
type Deps struct {
	Tx       TxRunner
	Clock    kernel.Clock
	Invoices InvoiceIssuer
	Logger   *slog.Logger
}

// NewService returns a Service.
func NewService(d Deps) *Service {
	return &Service{tx: d.Tx, clock: d.Clock, invoices: d.Invoices, logger: d.Logger}
}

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

// seesAllOrders: staff see only the orders they made (Q2).
func seesAllOrders(scope tenant.Scope) bool { return scope.Role != tenant.RoleStaff }

// discountLimit is how much the user may discount (Q8): the store's cap for
// staff, everything for managers and owners.
func discountLimit(scope tenant.Scope, st Store) domain.DiscountLimit {
	if scope.Role == tenant.RoleStaff {
		return domain.DiscountLimit(st.StaffDiscountCap)
	}
	return domain.NoDiscountLimit
}

// checkDocumentID refuses an order id the client did not generate as a
// UUID v7: lists are ordered and paged by id, which works because v7 ids
// grow with time (backend-go.md §8).
func checkDocumentID(id uuid.UUID) error {
	if id.Version() != 7 {
		return kernel.NewValidationError(kernel.FieldError{Field: "id", Message: "Mã đơn phải là UUID v7"})
	}
	return nil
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
