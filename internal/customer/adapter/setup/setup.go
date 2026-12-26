// Package setup implements the customer context's StoreInfo port with the
// setup context's app layer, on the caller's transaction (ADR-0004).
package setup

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"familyshop-hub/internal/customer/app"
	"familyshop-hub/internal/customer/domain"
	setupapp "familyshop-hub/internal/setup/app"
	setupdomain "familyshop-hub/internal/setup/domain"
)

// Stores adapts setup's StoreInfo and StoreReader.
type Stores struct {
	info   setupapp.StoreInfo
	reader setupapp.StoreReader
}

// New returns a Stores.
func New(info setupapp.StoreInfo, reader setupapp.StoreReader) Stores { return Stores{info, reader} }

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
	st := snap.Store
	return app.Store{
		Customers: snap.Capabilities.Has(setupdomain.CoreCustomer),
		ReadOnly:  snap.CheckWritable(),
		Name:      st.Info.Name,
		Address:   st.Info.Address,
		Phone:     st.Info.Phone.String(),
	}, nil
}

// Stores implements app.StoreInfo. The transaction is the household's, so
// every store of it is visible, closed ones included.
func (s Stores) Stores(ctx context.Context, householdID uuid.UUID) ([]app.StoreName, error) {
	all, err := s.reader.Visible(ctx)
	if err != nil {
		return nil, err
	}
	var out []app.StoreName
	for _, st := range all {
		if st.HouseholdID == householdID {
			out = append(out, app.StoreName{ID: st.ID, Name: st.Name, Closed: st.Status == setupdomain.StoreStatusClosed})
		}
	}
	return out, nil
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
