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

var statusCode = map[setupdomain.StoreStatus]string{
	setupdomain.StoreStatusActive: "ACTIVE", setupdomain.StoreStatusSuspended: "SUSPENDED", setupdomain.StoreStatusClosed: "CLOSED",
}

// Visible implements app.StoreDirectory.
func (d Directory) Visible(ctx context.Context) ([]app.StoreSummary, error) {
	stores, err := d.setup.Visible(ctx)
	if err != nil {
		return nil, translate(err)
	}
	out := make([]app.StoreSummary, 0, len(stores))
	for _, s := range stores {
		out = append(out, app.StoreSummary{ID: s.ID, HouseholdID: s.HouseholdID, Name: s.Name, Color: string(s.Color), Status: statusCode[s.Status]})
	}
	return out, nil
}

// HouseholdOf implements app.StoreDirectory.
func (d Directory) HouseholdOf(ctx context.Context, storeID uuid.UUID) (uuid.UUID, error) {
	id, err := d.setup.HouseholdOf(ctx, storeID)
	return id, translate(err)
}
