// Package app holds the catalog use cases: products and categories (UC-09)
// and the sample categories of a new store (UC-06).
package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// Service implements the catalog use cases.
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
	if !permission.Can(scope, perm) {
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

// writableStore loads the store of the scope and refuses a read-only one.
// Every catalog change goes through it, after the permission check.
func writableStore(ctx context.Context, r Repos, scope tenant.Scope) (Store, error) {
	st, err := r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return Store{}, err
	}
	return st, st.ReadOnly
}

// inStore reads a store's data in a read-only transaction.
func (s *Service) inStore(ctx context.Context, scope tenant.Scope, fn func(context.Context, Repos) error) error {
	if scope.StoreID == uuid.Nil {
		return tenant.ErrForbidden
	}
	return s.tx.InReadTx(ctx, scope.HouseholdID, fn)
}
