// Package setup implements the cashbook's StoreInfo port with the setup
// context's app layer, on the caller's transaction (ADR-0004).
package setup

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"familyshop-hub/internal/cashbook/app"
	"familyshop-hub/internal/cashbook/domain"
	setupapp "familyshop-hub/internal/setup/app"
	setupdomain "familyshop-hub/internal/setup/domain"
)

// Stores adapts setup's StoreInfo.
type Stores struct{ info setupapp.StoreInfo }

// New returns a Stores.
func New(info setupapp.StoreInfo) Stores { return Stores{info} }

func notFound(storeID uuid.UUID, err error) error {
	if errors.Is(err, setupapp.ErrNotFound) {
		return fmt.Errorf("store %s: %w", storeID, app.ErrNotFound)
	}
	return err
}

// Store implements app.StoreInfo.
func (s Stores) Store(ctx context.Context, householdID, storeID uuid.UUID) (app.Store, error) {
	snap, err := s.info.Snapshot(ctx, householdID, storeID)
	if err != nil {
		return app.Store{}, notFound(storeID, err)
	}
	return app.Store{Cashbook: snap.Capabilities.Has(setupdomain.CoreCashbook), ReadOnly: snap.CheckWritable()}, nil
}

// PaymentAccounts implements app.StoreInfo: a bank account serves bank
// transfers, a wallet e-wallet payments.
func (s Stores) PaymentAccounts(ctx context.Context, householdID, storeID uuid.UUID) ([]app.PaymentAccount, error) {
	accounts, err := s.info.PaymentAccounts(ctx, householdID, storeID)
	if err != nil {
		return nil, notFound(storeID, err)
	}
	out := make([]app.PaymentAccount, 0, len(accounts))
	for _, a := range accounts {
		method := domain.MethodBankTransfer
		if a.Kind == setupapp.PaymentAccountWallet {
			method = domain.MethodEWallet
		}
		out = append(out, app.PaymentAccount{ID: a.ID, Method: method})
	}
	return out, nil
}
