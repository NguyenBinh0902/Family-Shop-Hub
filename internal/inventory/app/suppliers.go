package app

import (
	"context"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// SupplierInput is the supplier form.
type SupplierInput struct{ Name, Phone, Address, Note string }

// Suppliers lists the household's suppliers for the receipt form. They are
// reached through a store and need stock.receive (Q10).
func (s *Service) Suppliers(ctx context.Context, scope tenant.Scope, q string) ([]domain.Supplier, error) {
	if err := require(scope, permission.StockReceive); err != nil {
		return nil, err
	}
	var out []domain.Supplier
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		var err error
		out, err = r.Suppliers.List(ctx, scope.HouseholdID, q)
		return err
	})
	return out, err
}

// CreateSupplier adds a supplier to the household, usually from the receipt
// form. The store it is created from must accept changes (BR-05).
func (s *Service) CreateSupplier(ctx context.Context, scope tenant.Scope, in SupplierInput) (domain.Supplier, error) {
	if err := require(scope, permission.StockReceive); err != nil {
		return domain.Supplier{}, err
	}
	sup, err := domain.NewSupplier(kernel.NewID(), scope.HouseholdID, in.Name, in.Phone, in.Address, in.Note, s.clock.Now())
	if err != nil {
		return domain.Supplier{}, err
	}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		st, err := r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID)
		if err != nil {
			return err
		}
		if st.ReadOnly != nil {
			return st.ReadOnly
		}
		return r.Suppliers.Create(ctx, sup)
	})
	return sup, err
}

// PaymentAccounts lists the accounts and wallets a supplier can be paid
// from (Q23).
func (s *Service) PaymentAccounts(ctx context.Context, scope tenant.Scope) ([]PaymentAccount, error) {
	if err := require(scope, permission.StockReceive); err != nil {
		return nil, err
	}
	var out []PaymentAccount
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		var err error
		out, err = r.Stores.PaymentAccounts(ctx, scope.HouseholdID, scope.StoreID)
		return err
	})
	return out, err
}
