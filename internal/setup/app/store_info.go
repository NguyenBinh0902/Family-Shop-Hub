package app

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/setup/domain"
)

// StoreSnapshot is what other contexts need to know about a store
// (domain/setup.md): its stored state and what its pinned type version
// allows. Setup is the only place that answers "does this store have
// capability X".
type StoreSnapshot struct {
	Store             domain.StoreState
	Capabilities      domain.CapabilitySet
	ProductAttributes []domain.AttributeDef
}

// CheckWritable rejects changes to a suspended or closed store (BR-05).
func (s StoreSnapshot) CheckWritable() error {
	st := domain.RestoreStore(s.Store)
	return st.CheckWritable()
}

// StoreInfo serves other contexts inside their own transaction: main.go
// builds it from the same transaction as their repositories (ADR-0004), so
// a mark made here commits or rolls back with their writes.
type StoreInfo struct {
	r     Repos
	types StoreTypes
}

// NewStoreInfo returns a StoreInfo over the repositories of one transaction.
func NewStoreInfo(r Repos, types StoreTypes) StoreInfo { return StoreInfo{r: r, types: types} }

// Snapshot returns a store of the household with its capabilities, or
// ErrNotFound.
func (si StoreInfo) Snapshot(ctx context.Context, householdID, storeID uuid.UUID) (StoreSnapshot, error) {
	st, err := si.r.Stores.Get(ctx, householdID, storeID)
	if err != nil {
		return StoreSnapshot{}, err
	}
	state := st.State()
	t, ok := si.types.Get(state.TypeCode, state.TypeVersion)
	if !ok {
		return StoreSnapshot{}, fmt.Errorf("store %s: unknown store type %s v%d", state.ID, state.TypeCode, state.TypeVersion)
	}
	return StoreSnapshot{Store: state, Capabilities: t.Capabilities, ProductAttributes: t.ProductAttributes}, nil
}

// MarkCostingLocked records the store's first stock transaction, after
// which the costing method can no longer change (BR-08). Later calls keep
// the first time.
func (si StoreInfo) MarkCostingLocked(ctx context.Context, householdID, storeID uuid.UUID, at time.Time) error {
	return si.r.Stores.MarkCostingLocked(ctx, householdID, storeID, at)
}

// MarkHasTransactions records that the store has a transaction, which locks
// its type and business entity (BR-04). Every context that records a
// transaction calls it.
func (si StoreInfo) MarkHasTransactions(ctx context.Context, householdID, storeID uuid.UUID) error {
	return si.r.Stores.MarkHasTransactions(ctx, householdID, storeID)
}

// PaymentAccountKind says whether a payment account is a bank account or an
// e-wallet.
type PaymentAccountKind int

// Payment account kinds.
const (
	PaymentAccountUnknown PaymentAccountKind = iota
	PaymentAccountBank
	PaymentAccountWallet
)

// PaymentAccount is an active bank account or wallet of a store's business
// entity, as a payment form lists it: the bank or wallet name and the last
// four characters of the number, never the whole number (UC-12, Q23).
type PaymentAccount struct {
	ID    uuid.UUID
	Kind  PaymentAccountKind
	Name  string
	Last4 string
}

// PaymentAccounts lists the active accounts and wallets of the store's
// business entity, banks first.
func (si StoreInfo) PaymentAccounts(ctx context.Context, householdID, storeID uuid.UUID) ([]PaymentAccount, error) {
	st, err := si.r.Stores.Get(ctx, householdID, storeID)
	if err != nil {
		return nil, err
	}
	entityID := st.State().BusinessEntityID
	banks, err := si.r.Entities.BankAccounts(ctx, householdID, entityID)
	if err != nil {
		return nil, err
	}
	wallets, err := si.r.Entities.Wallets(ctx, householdID, entityID)
	if err != nil {
		return nil, err
	}
	var out []PaymentAccount
	for _, a := range banks {
		if s := a.State(); s.Status == domain.AccountStatusActive {
			out = append(out, PaymentAccount{ID: s.ID, Kind: PaymentAccountBank, Name: s.BankName, Last4: last4(s.AccountNumber)})
		}
	}
	for _, w := range wallets {
		if s := w.State(); s.Status == domain.AccountStatusActive {
			out = append(out, PaymentAccount{ID: s.ID, Kind: PaymentAccountWallet, Name: s.Provider, Last4: last4(s.Account)})
		}
	}
	return out, nil
}

func last4(s string) string {
	r := []rune(s)
	return string(r[max(0, len(r)-4):])
}
