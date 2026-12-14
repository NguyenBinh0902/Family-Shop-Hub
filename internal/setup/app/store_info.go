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
