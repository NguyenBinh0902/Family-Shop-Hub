// Package app holds the inventory use cases: suppliers, purchase receipts
// (UC-12), stock counts (UC-14) and the stock list (UC-15).
package app

import (
	"context"
	"errors"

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
	st, err := r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return Store{}, err
	}
	if !st.QuantityStock {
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
