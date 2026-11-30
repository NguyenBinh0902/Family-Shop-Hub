package domain

import (
	"time"

	"github.com/google/uuid"
)

const invitationTTL = 7 * 24 * time.Hour

// InvitationStatus is the state of an invitation. The zero value is invalid.
type InvitationStatus int

// Invitation statuses. Expired is derived from the clock and never stored.
const (
	InvitationStatusUnknown InvitationStatus = iota
	InvitationStatusPending
	InvitationStatusAccepted
	InvitationStatusRevoked
	InvitationStatusExpired
)

// InvitationState is the stored form of an Invitation.
type InvitationState struct {
	ID          uuid.UUID
	HouseholdID uuid.UUID
	Assignment  Assignment
	CodeHash    TokenHash
	Status      InvitationStatus
	CreatedBy   uuid.UUID
	CreatedAt   time.Time
	ExpiresAt   time.Time
	AcceptedBy  uuid.UUID
}

// Invitation lets one person join a household, once, within seven days (UC-03).
type Invitation struct{ s InvitationState }

// NewInvitation creates a pending invitation.
func NewInvitation(id, householdID uuid.UUID, a Assignment, hash TokenHash, by uuid.UUID, now time.Time) Invitation {
	return Invitation{InvitationState{
		ID: id, HouseholdID: householdID, Assignment: a, CodeHash: hash,
		Status: InvitationStatusPending, CreatedBy: by, CreatedAt: now, ExpiresAt: now.Add(invitationTTL),
	}}
}

// RestoreInvitation rebuilds a stored invitation.
func RestoreInvitation(s InvitationState) Invitation { return Invitation{s} }

// State returns the stored form.
func (i *Invitation) State() InvitationState { return i.s }

// Status returns the state at now.
func (i *Invitation) Status(now time.Time) InvitationStatus {
	if i.s.Status == InvitationStatusPending && !now.Before(i.s.ExpiresAt) {
		return InvitationStatusExpired
	}
	return i.s.Status
}

// CheckOpen returns nil if the invitation can still be accepted or revoked,
// and otherwise an error saying why not.
func (i *Invitation) CheckOpen(now time.Time) error {
	switch i.Status(now) {
	case InvitationStatusPending:
		return nil
	case InvitationStatusAccepted:
		return ErrInvitationUsed
	case InvitationStatusRevoked:
		return ErrInvitationRevoked
	default:
		return ErrInvitationExpired
	}
}

// Accept uses the invitation up.
func (i *Invitation) Accept(by uuid.UUID, now time.Time) error {
	if err := i.CheckOpen(now); err != nil {
		return err
	}
	i.s.Status, i.s.AcceptedBy = InvitationStatusAccepted, by
	return nil
}

// Revoke withdraws the invitation (UC-04).
func (i *Invitation) Revoke(now time.Time) error {
	if err := i.CheckOpen(now); err != nil {
		return err
	}
	i.s.Status = InvitationStatusRevoked
	return nil
}
