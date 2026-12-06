package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/tenant"
)

// Me is the logged-in user, their active memberships and the stores they may
// enter with their role in each.
type Me struct {
	User        domain.UserState
	Memberships []OwnMembership
	Stores      []MyStore
}

// MyStore is a store the user may enter and the role they act with there.
type MyStore struct {
	StoreSummary
	Role kernel.Role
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
		if me.Memberships, err = r.Memberships.ListOwn(ctx, userID); err != nil {
			return err
		}
		stores, err := r.Stores.Visible(ctx)
		if err != nil {
			return err
		}
		me.Stores = storeRoles(me.Memberships, stores)
		return nil
	})
	return me, err
}

// storeRoles gives each store the role the user acts with there, the same
// rule as ResolveStore: an owner of the household is OWNER everywhere in it,
// anyone else has the role held at that store.
func storeRoles(memberships []OwnMembership, stores []StoreSummary) []MyStore {
	out := make([]MyStore, 0, len(stores))
	for _, st := range stores {
		best := kernel.RoleUnknown
		for _, m := range memberships {
			role := m.Assignment.Role()
			if m.HouseholdID == st.HouseholdID && (role == kernel.RoleOwner || m.Assignment.StoreID() == st.ID) &&
				(best == kernel.RoleUnknown || role < best) {
				best = role
			}
		}
		// RLS only shows stores reachable through a membership, so best is
		// always set; skip rather than show a store without a role.
		if best != kernel.RoleUnknown {
			out = append(out, MyStore{StoreSummary: st, Role: best})
		}
	}
	return out
}

// ResolveStore implements tenant.Resolver for store routes (BR-02): the
// store's household owner acts as OWNER, a member of that store with their
// role there, anyone else is refused. The user-scoped transaction only finds
// stores the user may enter, so a store of another household does not exist.
func (s *Service) ResolveStore(ctx context.Context, userID, storeID uuid.UUID) (tenant.Scope, error) {
	scope := tenant.Scope{StoreID: storeID, UserID: userID}
	err := s.tx.InUserTx(ctx, userID, func(ctx context.Context, r Repos) error {
		householdID, err := r.Stores.HouseholdOf(ctx, storeID)
		if errors.Is(err, ErrNotFound) {
			return tenant.ErrForbidden
		}
		if err != nil {
			return err
		}
		scope.HouseholdID = householdID
		own, err := r.Memberships.ListOwn(ctx, userID)
		if err != nil {
			return err
		}
		for _, m := range own {
			if m.HouseholdID != householdID {
				continue
			}
			role := m.Assignment.Role()
			if role == kernel.RoleOwner || m.Assignment.StoreID() == storeID {
				if scope.Role == kernel.RoleUnknown || role < scope.Role {
					scope.Role = role
				}
			}
		}
		if scope.Role == kernel.RoleUnknown {
			return tenant.ErrForbidden
		}
		return nil
	})
	if err != nil {
		return tenant.Scope{}, err
	}
	return scope, nil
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
