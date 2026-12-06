// Package app holds the identity use cases and the ports they need.
package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
)

// ErrNotFound is returned by repositories when a row does not exist.
var ErrNotFound = errors.New("identity: not found")

// Repos are the repositories of one transaction (ADR-0004).
type Repos struct {
	Users         UserRepository
	Sessions      SessionRepository
	LoginAttempts LoginAttemptRepository
	OTPs          OTPRepository
	Households    HouseholdRepository
	Memberships   MembershipRepository
	Invitations   InvitationRepository
	Stores        StoreDirectory
	Audit         AuditLogger
}

// TxRunner opens transactions. *db.TxRunner[Repos] implements it.
type TxRunner interface {
	InTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
	InReadTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
	InSystemTx(ctx context.Context, fn func(context.Context, Repos) error) error
	InUserTx(ctx context.Context, userID uuid.UUID, fn func(context.Context, Repos) error) error
}

// UserRepository stores accounts. Create returns domain.ErrPhoneTaken if the
// phone number already has one.
type UserRepository interface {
	Create(ctx context.Context, u domain.User) error
	ByPhone(ctx context.Context, phone kernel.Phone) (domain.User, error)
	ByID(ctx context.Context, id uuid.UUID) (domain.User, error)
	SetPassword(ctx context.Context, id uuid.UUID, hash string) error
}

// SessionRepository stores sessions by token hash.
type SessionRepository interface {
	Create(ctx context.Context, s domain.Session) error
	// Active returns a session that is neither revoked nor expired and whose
	// user may log in.
	Active(ctx context.Context, hash domain.TokenHash, now time.Time) (domain.Session, error)
	Touch(ctx context.Context, s domain.Session) error
	Revoke(ctx context.Context, hash domain.TokenHash, now time.Time) error
	RevokeAll(ctx context.Context, userID uuid.UUID, now time.Time) error
}

// LoginAttemptRepository stores login guards. Lock holds the row until the
// transaction ends, creating it if needed.
type LoginAttemptRepository interface {
	Lock(ctx context.Context, phone kernel.Phone) (domain.LoginGuard, error)
	Save(ctx context.Context, phone kernel.Phone, g domain.LoginGuard) error
}

// OTPRepository stores password reset codes.
type OTPRepository interface {
	Create(ctx context.Context, o domain.OTP) error
	// Latest returns the newest code of the number and locks it.
	Latest(ctx context.Context, phone kernel.Phone) (domain.OTP, error)
	CountSince(ctx context.Context, phone kernel.Phone, since time.Time) (int, error)
	Save(ctx context.Context, o domain.OTP) error
}

// OTPSender delivers a password reset code to its owner.
type OTPSender interface {
	Send(ctx context.Context, phone kernel.Phone, code string) error
}

// HouseholdRepository stores households.
type HouseholdRepository interface {
	Create(ctx context.Context, h domain.Household) error
	Get(ctx context.Context, id uuid.UUID) (domain.Household, error)
	// Lock serializes changes to the household's members until the
	// transaction ends, so that counting them is safe (BR-27, BR-36).
	Lock(ctx context.Context, id uuid.UUID) (domain.Household, error)
}

// OwnMembership is a membership as seen by the member.
type OwnMembership struct {
	ID              uuid.UUID
	HouseholdID     uuid.UUID
	HouseholdName   string
	HouseholdStatus domain.HouseholdStatus
	Assignment      domain.Assignment
}

// MembershipRepository stores memberships.
type MembershipRepository interface {
	Create(ctx context.Context, m domain.Membership) error
	// GetForUpdate returns a membership of the household, locked.
	GetForUpdate(ctx context.Context, householdID, id uuid.UUID) (domain.Membership, error)
	// OfUser returns the user's active memberships in the household.
	OfUser(ctx context.Context, householdID, userID uuid.UUID) ([]domain.Membership, error)
	// Members returns the active members with their roles.
	Members(ctx context.Context, householdID uuid.UUID) ([]Member, error)
	Revoke(ctx context.Context, m domain.Membership) error
	CountOwners(ctx context.Context, householdID uuid.UUID) (int, error)
	// CountMembers counts distinct users with an active membership (BR-27).
	CountMembers(ctx context.Context, householdID uuid.UUID) (int, error)
	// ListOwn returns the user's active memberships, grouped by household.
	ListOwn(ctx context.Context, userID uuid.UUID) ([]OwnMembership, error)
}

// Member is a person and their active roles in a household.
type Member struct {
	UserID      uuid.UUID
	DisplayName string
	Phone       kernel.Phone
	Roles       []domain.MembershipState
}

// InvitationRepository stores invitations.
type InvitationRepository interface {
	Create(ctx context.Context, i domain.Invitation) error
	// HouseholdOf finds the household of a code before the household is
	// known; ErrNotFound if no invitation has it.
	HouseholdOf(ctx context.Context, hash domain.TokenHash) (uuid.UUID, error)
	ByCodeForUpdate(ctx context.Context, householdID uuid.UUID, hash domain.TokenHash) (domain.Invitation, error)
	ByIDForUpdate(ctx context.Context, householdID, id uuid.UUID) (domain.Invitation, error)
	Pending(ctx context.Context, householdID uuid.UUID, now time.Time) ([]domain.Invitation, error)
	Save(ctx context.Context, i domain.Invitation) error
}

// Store is what identity needs to know about a store.
type Store struct {
	Name   string
	Closed bool
}

// StoreDirectory looks up stores; setup implements it. Both methods return
// ErrNotFound for a store that does not exist or, in a user-scoped
// transaction, one the user may not enter.
type StoreDirectory interface {
	Store(ctx context.Context, householdID, storeID uuid.UUID) (Store, error)
	HouseholdOf(ctx context.Context, storeID uuid.UUID) (uuid.UUID, error)
	// Visible lists the stores the user of a user-scoped transaction may
	// enter, across households.
	Visible(ctx context.Context) ([]StoreSummary, error)
}

// StoreSummary is a store as the store switcher shows it. Color and status
// are setup's codes, passed through.
type StoreSummary struct {
	ID, HouseholdID uuid.UUID
	Name            string
	Color, Status   string
}

// AuditLogger records sensitive actions (BR-26). *audit.Writer implements it.
type AuditLogger interface {
	Record(ctx context.Context, e audit.Entry) error
}

// PasswordHasher hashes passwords slowly on purpose, so it must be called
// outside transactions.
type PasswordHasher interface {
	Hash(ctx context.Context, password string) (string, error)
	Verify(ctx context.Context, hash, password string) (bool, error)
}
