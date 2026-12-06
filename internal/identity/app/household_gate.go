package app

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/identity/domain"
)

// HouseholdGate gives other contexts the household rules they need, inside
// their own transaction: main.go builds it from the same transaction as their
// repositories (ADR-0004).
type HouseholdGate struct{ r Repos }

// NewHouseholdGate returns a gate over the repositories of one transaction.
func NewHouseholdGate(r Repos) HouseholdGate { return HouseholdGate{r} }

// LockWritable locks the household row until the transaction ends and
// returns it, or ErrHouseholdSuspended if it accepts no changes. Holding the
// lock makes counting the household's stores safe (BR-27).
func (g HouseholdGate) LockWritable(ctx context.Context, householdID uuid.UUID) (domain.HouseholdState, error) {
	h, err := lockWritable(ctx, g.r, householdID)
	if err != nil {
		return domain.HouseholdState{}, err
	}
	return h.State(), nil
}
