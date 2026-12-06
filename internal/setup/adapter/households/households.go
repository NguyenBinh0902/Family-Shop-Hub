// Package households implements setup's HouseholdGate port with identity,
// which owns households. It calls identity's app layer only; main.go hands it
// identity repositories built from the same transaction (ADR-0004).
package households

import (
	"context"

	"github.com/google/uuid"

	identityapp "familyshop-hub/internal/identity/app"
	"familyshop-hub/internal/setup/app"
)

// Gate adapts identity's HouseholdGate.
type Gate struct{ identity identityapp.HouseholdGate }

// New returns a Gate.
func New(identity identityapp.HouseholdGate) Gate { return Gate{identity} }

// LockWritable implements app.HouseholdGate.
func (g Gate) LockWritable(ctx context.Context, householdID uuid.UUID) (app.Household, error) {
	h, err := g.identity.LockWritable(ctx, householdID)
	if err != nil {
		return app.Household{}, err
	}
	return app.Household{MaxStores: h.MaxStores}, nil
}
