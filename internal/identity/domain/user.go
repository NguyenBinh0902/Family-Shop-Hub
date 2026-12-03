package domain

import (
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// UserStatus is the state of an account. The zero value is invalid.
type UserStatus int

// User statuses.
const (
	UserStatusUnknown UserStatus = iota
	UserStatusActive
	UserStatusDisabled
)

// UserState is the stored form of a User.
type UserState struct {
	ID           uuid.UUID
	Phone        kernel.Phone
	DisplayName  string
	PasswordHash string
	Status       UserStatus
	CreatedAt    time.Time
}

// User is an account, shared by every household the person belongs to.
type User struct{ s UserState }

// NewUser creates an active account from validated input.
func NewUser(id uuid.UUID, r Registration, passwordHash string, now time.Time) User {
	return User{UserState{
		ID: id, Phone: r.Phone, DisplayName: r.DisplayName,
		PasswordHash: passwordHash, Status: UserStatusActive, CreatedAt: now,
	}}
}

// RestoreUser rebuilds a stored user.
func RestoreUser(s UserState) User { return User{s} }

// State returns the stored form.
func (u User) State() UserState { return u.s }

// CanLogin reports whether the account may hold sessions.
func (u User) CanLogin() bool { return u.s.Status == UserStatusActive }
