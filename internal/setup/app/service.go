package app

import (
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// Service implements the setup use cases.
type Service struct {
	tx    TxRunner
	clock kernel.Clock
	types StoreTypes
}

// Deps are the dependencies of a Service.
type Deps struct {
	Tx    TxRunner
	Clock kernel.Clock
	Types StoreTypes
}

// NewService returns a Service.
func NewService(d Deps) *Service { return &Service{tx: d.Tx, clock: d.Clock, types: d.Types} }

func require(scope tenant.Scope, perm permission.Permission) error {
	if !permission.Can(scope, perm) {
		return tenant.ErrForbidden
	}
	return nil
}
