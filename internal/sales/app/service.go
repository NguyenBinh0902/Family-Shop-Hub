// Package app holds the sales use cases: counter sales (UC-16), viewing an
// order (UC-21) and cancelling it (UC-20).
package app

import (
	"errors"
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
