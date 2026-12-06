// Package stores implements identity's StoreDirectory port with setup, which
// owns stores. It calls setup's app layer only; main.go hands it setup
// repositories built from the same transaction (ADR-0004).
package stores

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/identity/app"
	setupapp "familyshop-hub/internal/setup/app"
	setupdomain "familyshop-hub/internal/setup/domain"
)

// Directory adapts setup's StoreReader.
type Directory struct{ setup setupapp.StoreReader }

// New returns a Directory.
func New(setup setupapp.StoreReader) Directory { return Directory{setup} }

func translate(err error) error {
	if errors.Is(err, setupapp.ErrNotFound) {
		return app.ErrNotFound
	}
	return err
}

// Store implements app.StoreDirectory.
func (d Directory) Store(ctx context.Context, householdID, storeID uuid.UUID) (app.Store, error) {
	st, err := d.setup.Store(ctx, householdID, storeID)
	if err != nil {
		return app.Store{}, translate(err)
	}
	return app.Store{Name: st.Info.Name, Closed: st.Status == setupdomain.StoreStatusClosed}, nil
}

// HouseholdOf implements app.StoreDirectory.
func (d Directory) HouseholdOf(ctx context.Context, storeID uuid.UUID) (uuid.UUID, error) {
	id, err := d.setup.HouseholdOf(ctx, storeID)
	return id, translate(err)
}
