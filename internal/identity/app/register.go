package app

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
)

// RegisterCommand is the input of Register.
type RegisterCommand struct {
	Phone, DisplayName, Password, HouseholdName string
}

// LoggedIn is the result of use cases that start a session. Token goes into
// the cookie and nowhere else.
type LoggedIn struct {
	User  domain.UserState
	Token string
}

// Register creates an account with its household and logs in (UC-01).
func (s *Service) Register(ctx context.Context, cmd RegisterCommand) (LoggedIn, error) {
	reg, err := domain.ParseRegistration(cmd.Phone, cmd.DisplayName, cmd.Password, &cmd.HouseholdName)
	if err != nil {
		return LoggedIn{}, err
	}
	hash, err := s.hasher.Hash(ctx, cmd.Password)
	if err != nil {
		return LoggedIn{}, err
	}
	token, tokenHash, err := domain.NewToken(s.random)
	if err != nil {
		return LoggedIn{}, err
	}
	owner, err := domain.NewAssignment(kernel.RoleOwner, uuid.Nil)
	if err != nil {
		return LoggedIn{}, err
	}

	now := s.clock.Now()
	user := domain.NewUser(kernel.NewID(), reg, hash, now)
	userID := user.State().ID
	household := domain.NewHousehold(kernel.NewID(), reg.HouseholdName, now)
	householdID := household.State().ID
	membership := domain.NewMembership(kernel.NewID(), householdID, userID, owner, now)

	err = s.tx.InTx(ctx, householdID, func(ctx context.Context, r Repos) error {
		if err := r.Users.Create(ctx, user); err != nil {
			return err
		}
		if err := r.Households.Create(ctx, household); err != nil {
			return err
		}
		if err := r.Memberships.Create(ctx, membership); err != nil {
			return err
		}
		if err := r.Audit.Record(ctx, audit.Entry{
			HouseholdID: householdID, ActorID: userID,
			Action: "household.created", TargetType: "household", TargetID: householdID,
			After: map[string]any{"name": reg.HouseholdName},
		}); err != nil {
			return err
		}
		return r.Sessions.Create(ctx, domain.NewSession(tokenHash, userID, now))
	})
	if err != nil {
		return LoggedIn{}, err
	}
	return LoggedIn{User: user.State(), Token: token}, nil
}
