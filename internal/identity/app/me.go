package app

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/tenant"
)

// Me is the logged-in user and their active memberships.
type Me struct {
	User        domain.UserState
	Memberships []OwnMembership
}

// Me returns the logged-in user (UC-01).
func (s *Service) Me(ctx context.Context, userID uuid.UUID) (Me, error) {
	var me Me
	err := s.tx.InUserTx(ctx, userID, func(ctx context.Context, r Repos) error {
		u, err := r.Users.ByID(ctx, userID)
		if err != nil {
			return err
		}
		me.User = u.State()
		me.Memberships, err = r.Memberships.ListOwn(ctx, userID)
		return err
	})
	return me, err
}

// ResolveHousehold implements tenant.Resolver: it turns the household in a URL
// into a scope, if the user belongs to it (BR-02). A scope has no store here,
// so for managers and staff permission.Can denies everything: household-level
// routes are for owners.
func (s *Service) ResolveHousehold(ctx context.Context, userID, householdID uuid.UUID) (tenant.Scope, error) {
	scope := tenant.Scope{HouseholdID: householdID, UserID: userID}
	err := s.tx.InUserTx(ctx, userID, func(ctx context.Context, r Repos) error {
		own, err := r.Memberships.ListOwn(ctx, userID)
		if err != nil {
			return err
		}
		for _, m := range own {
			if m.HouseholdID != householdID {
				continue
			}
			// Roles are ordered from highest to lowest.
			if role := m.Assignment.Role(); scope.Role == kernel.RoleUnknown || role < scope.Role {
				scope.Role = role
			}
		}
		return nil
	})
	if err != nil {
		return tenant.Scope{}, err
	}
	if scope.Role == kernel.RoleUnknown {
		return tenant.Scope{}, tenant.ErrForbidden
	}
	return scope, nil
}
