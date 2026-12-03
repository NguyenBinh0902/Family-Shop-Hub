package domain

import (
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// Assignment is a role and where it applies: owners act on the whole
// household, the other roles on exactly one store.
type Assignment struct {
	role    kernel.Role
	storeID uuid.UUID
}

// NewAssignment validates the combination; storeID is uuid.Nil for owners.
func NewAssignment(role kernel.Role, storeID uuid.UUID) (Assignment, error) {
	var f kernel.FieldError
	switch role {
	case kernel.RoleOwner:
		if storeID == uuid.Nil {
			return Assignment{role, storeID}, nil
		}
		f = kernel.FieldError{Field: "storeId", Message: "Chủ hộ có quyền ở mọi cửa hàng, không chọn cửa hàng"}
	case kernel.RoleManager, kernel.RoleStaff:
		if storeID != uuid.Nil {
			return Assignment{role, storeID}, nil
		}
		f = kernel.FieldError{Field: "storeId", Message: "Hãy chọn cửa hàng"}
	default:
		f = kernel.FieldError{Field: "role", Message: "Vai trò không hợp lệ"}
	}
	return Assignment{}, kernel.NewValidationError(f)
}

// Role returns the role.
func (a Assignment) Role() kernel.Role { return a.role }

// StoreID returns the store, or uuid.Nil for owners.
func (a Assignment) StoreID() uuid.UUID { return a.storeID }

// MembershipStatus is the state of a membership. The zero value is invalid.
type MembershipStatus int

// Membership statuses.
const (
	MembershipStatusUnknown MembershipStatus = iota
	MembershipStatusActive
	MembershipStatusRevoked
)

// MembershipState is the stored form of a Membership.
type MembershipState struct {
	ID          uuid.UUID
	HouseholdID uuid.UUID
	UserID      uuid.UUID
	Assignment  Assignment
	Status      MembershipStatus
	CreatedAt   time.Time
	RevokedAt   *time.Time
	RevokedBy   uuid.UUID
}

// Membership gives a user a role in a household. Revoking keeps the record,
// so past orders still show who made them (UC-04).
type Membership struct{ s MembershipState }

// NewMembership creates an active membership.
func NewMembership(id, householdID, userID uuid.UUID, a Assignment, now time.Time) Membership {
	return Membership{MembershipState{
		ID: id, HouseholdID: householdID, UserID: userID, Assignment: a,
		Status: MembershipStatusActive, CreatedAt: now,
	}}
}

// RestoreMembership rebuilds a stored membership.
func RestoreMembership(s MembershipState) Membership { return Membership{s} }

// State returns the stored form.
func (m *Membership) State() MembershipState { return m.s }

// Active reports whether the membership currently grants its role.
func (m *Membership) Active() bool { return m.s.Status == MembershipStatusActive }

// Revoke ends the membership. The caller checks BR-36 first.
func (m *Membership) Revoke(by uuid.UUID, now time.Time) error {
	if !m.Active() {
		return ErrMembershipRevoked
	}
	m.s.Status, m.s.RevokedAt, m.s.RevokedBy = MembershipStatusRevoked, &now, by
	return nil
}

// CheckCanAssign decides whether a user with the given memberships in the
// household may also receive a. An owner already has every right; otherwise a
// user has at most one role per store. Becoming an owner is always possible
// and leaves the store roles in place.
func CheckCanAssign(existing []Membership, a Assignment) error {
	for i := range existing {
		m := &existing[i]
		if !m.Active() {
			continue
		}
		held := m.s.Assignment
		switch {
		case held.role == kernel.RoleOwner, held == a:
			return ErrAlreadyMember
		case held.storeID == a.storeID:
			return ErrHasRoleAtStore
		}
	}
	return nil
}
