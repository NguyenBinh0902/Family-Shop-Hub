package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
)

// RegisterCommand is the input of Register. Exactly one of HouseholdName
// and InvitationCode is set.
type RegisterCommand struct {
	Phone, DisplayName, Password string
	HouseholdName                *string
	InvitationCode               *string
}

// LoggedIn is the result of use cases that start a session. Token goes into
// the cookie and nowhere else.
type LoggedIn struct {
	User  domain.UserState
	Token string
}

var errOneOf = kernel.NewValidationError(
	kernel.FieldError{Field: "householdName", Message: "Nhập tên hộ, hoặc dùng link mời"},
	kernel.FieldError{Field: "invitationCode", Message: "Nhập tên hộ, hoặc dùng link mời"},
)

// Register creates an account and logs in. With a household name it also
// creates the household (UC-01); with an invitation code it joins the
// household that sent it instead (UC-03).
func (s *Service) Register(ctx context.Context, cmd RegisterCommand) (LoggedIn, error) {
	if (cmd.HouseholdName == nil) == (cmd.InvitationCode == nil) {
		return LoggedIn{}, errOneOf
	}
	reg, err := domain.ParseRegistration(cmd.Phone, cmd.DisplayName, cmd.Password, cmd.HouseholdName)
	if err != nil {
		return LoggedIn{}, err
	}
	var (
		codeHash    domain.TokenHash
		householdID uuid.UUID
	)
	if cmd.InvitationCode != nil {
		// Before the slow hash: a bad link should not cost one.
		if codeHash, householdID, err = s.findInvitation(ctx, *cmd.InvitationCode); err != nil {
			return LoggedIn{}, err
		}
	}
	hash, err := s.hasher.Hash(ctx, cmd.Password)
	if err != nil {
		return LoggedIn{}, err
	}
	token, tokenHash, err := domain.NewToken(s.random)
	if err != nil {
		return LoggedIn{}, err
	}

	now := s.clock.Now()
	user := domain.NewUser(kernel.NewID(), reg, hash, now)
	userID := user.State().ID
	create := func(ctx context.Context, r Repos) error {
		if err := r.Users.Create(ctx, user); err != nil {
			return err
		}
		return r.Sessions.Create(ctx, domain.NewSession(tokenHash, userID, now))
	}

	if cmd.InvitationCode != nil {
		err = s.tx.InTx(ctx, householdID, func(ctx context.Context, r Repos) error {
			if err := create(ctx, r); err != nil {
				return err
			}
			return s.accept(ctx, r, householdID, codeHash, userID, now)
		})
	} else {
		err = s.createHousehold(ctx, reg.HouseholdName, userID, now, create)
	}
	if err != nil {
		return LoggedIn{}, err
	}
	return LoggedIn{User: user.State(), Token: token}, nil
}

// createHousehold creates a household owned by userID, after running before
// in the same transaction.
func (s *Service) createHousehold(ctx context.Context, name string, userID uuid.UUID, now time.Time,
	before func(context.Context, Repos) error,
) error {
	owner, err := domain.NewAssignment(kernel.RoleOwner, uuid.Nil)
	if err != nil {
		return err
	}
	household := domain.NewHousehold(kernel.NewID(), name, now)
	householdID := household.State().ID
	membership := domain.NewMembership(kernel.NewID(), householdID, userID, owner, now)

	return s.tx.InTx(ctx, householdID, func(ctx context.Context, r Repos) error {
		if err := before(ctx, r); err != nil {
			return err
		}
		if err := r.Households.Create(ctx, household); err != nil {
			return err
		}
		if err := r.Memberships.Create(ctx, membership); err != nil {
			return err
		}
		return r.Audit.Record(ctx, audit.Entry{
			HouseholdID: householdID, ActorID: userID,
			Action: "household.created", TargetType: "household", TargetID: householdID,
			After: map[string]any{"name": name},
		})
	})
}
