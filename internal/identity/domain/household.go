package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Limits of the FREE plan (BR-27).
const (
	planFree          = "FREE"
	freePlanMaxStores = 5
	freePlanMaxMember = 20
)

// HouseholdStatus is the state of a household. The zero value is invalid.
type HouseholdStatus int

// Household statuses.
const (
	HouseholdStatusUnknown HouseholdStatus = iota
	HouseholdStatusActive
	HouseholdStatusSuspended
)

// HouseholdState is the stored form of a Household.
type HouseholdState struct {
	ID         uuid.UUID
	Name       string
	PlanCode   string
	MaxStores  int
	MaxMembers int
	Status     HouseholdStatus
	CreatedAt  time.Time
}

// Household is the tenant. Its checks take counts of memberships, which are
// only meaningful while the household row is locked.
type Household struct{ s HouseholdState }

// NewHousehold creates a household on the FREE plan from a validated name.
func NewHousehold(id uuid.UUID, name string, now time.Time) Household {
	return Household{HouseholdState{
		ID: id, Name: name, PlanCode: planFree, MaxStores: freePlanMaxStores, MaxMembers: freePlanMaxMember,
		Status: HouseholdStatusActive, CreatedAt: now,
	}}
}

// RestoreHousehold rebuilds a stored household.
func RestoreHousehold(s HouseholdState) Household { return Household{s} }

// State returns the stored form.
func (h Household) State() HouseholdState { return h.s }

// CheckWritable rejects changes to a household that is not active.
func (h Household) CheckWritable() error {
	if h.s.Status != HouseholdStatusActive {
		return ErrHouseholdSuspended
	}
	return nil
}

// CheckCanInvite applies BR-27 when creating an invitation. members counts
// distinct active users; pending invitations do not count.
func (h Household) CheckCanInvite(members int) error {
	if members >= h.s.MaxMembers {
		return ErrMemberLimit.WithMessage(fmt.Sprintf("Hộ đã đủ %d thành viên.", h.s.MaxMembers))
	}
	return nil
}

// CheckCanAdd applies BR-27 when someone joins. A person who already belongs
// to the household does not increase the count, even when it is full.
func (h Household) CheckCanAdd(members int, alreadyInHousehold bool) error {
	if alreadyInHousehold {
		return nil
	}
	return h.CheckCanInvite(members)
}

// CheckCanRevokeOwners applies BR-36: revoking some of the active owners must
// leave at least one.
func CheckCanRevokeOwners(activeOwners, revoking int) error {
	if revoking > 0 && activeOwners-revoking < 1 {
		return ErrLastOwner
	}
	return nil
}
