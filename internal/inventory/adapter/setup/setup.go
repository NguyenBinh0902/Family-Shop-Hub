// Package setup implements inventory's StoreInfo port with the setup
// context's app layer, on the caller's transaction (ADR-0004).
package setup

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
	setupapp "familyshop-hub/internal/setup/app"
	setupdomain "familyshop-hub/internal/setup/domain"
)

// Stores adapts setup's StoreInfo.
type Stores struct{ setup setupapp.StoreInfo }

// New returns a Stores.
func New(setup setupapp.StoreInfo) Stores { return Stores{setup} }

func notFound(storeID uuid.UUID, err error) error {
	if errors.Is(err, setupapp.ErrNotFound) {
		return fmt.Errorf("store %s: %w", storeID, app.ErrNotFound)
	}
	return err
}

// Store implements app.StoreInfo.
func (s Stores) Store(ctx context.Context, householdID, storeID uuid.UUID) (app.Store, error) {
	snap, err := s.setup.Snapshot(ctx, householdID, storeID)
	if err != nil {
		return app.Store{}, notFound(storeID, err)
	}
	return app.Store{
		QuantityStock:      snap.Capabilities.Has(setupdomain.InvQuantity),
		SerialStock:        snap.Capabilities.Has(setupdomain.InvSerial),
		AllowNegativeStock: snap.Store.AllowNegativeStock,
		ReadOnly:           snap.CheckWritable(),
	}, nil
}

// PaymentAccounts implements app.StoreInfo: a bank account serves bank
// transfers, a wallet e-wallet payments.
func (s Stores) PaymentAccounts(ctx context.Context, householdID, storeID uuid.UUID) ([]app.PaymentAccount, error) {
	accounts, err := s.setup.PaymentAccounts(ctx, householdID, storeID)
	if err != nil {
		return nil, notFound(storeID, err)
	}
	out := make([]app.PaymentAccount, 0, len(accounts))
	for _, a := range accounts {
		method := domain.PaymentBankTransfer
		if a.Kind == setupapp.PaymentAccountWallet {
			method = domain.PaymentEWallet
		}
		out = append(out, app.PaymentAccount{ID: a.ID, Method: method, Name: a.Name, Last4: a.Last4})
	}
	return out, nil
}

// MarkCostingLocked implements app.StoreInfo.
func (s Stores) MarkCostingLocked(ctx context.Context, householdID, storeID uuid.UUID, at time.Time) error {
	return s.setup.MarkCostingLocked(ctx, householdID, storeID, at)
}

// MarkHasTransactions implements app.StoreInfo.
func (s Stores) MarkHasTransactions(ctx context.Context, householdID, storeID uuid.UUID) error {
	return s.setup.MarkHasTransactions(ctx, householdID, storeID)
}
