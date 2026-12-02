package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// canManage applies member.manage (UC-03, UC-04).
func canManage(scope tenant.Scope) error {
	if !permission.Can(scope, permission.MemberManage) {
		return tenant.ErrForbidden
	}
	return nil
}

// lockWritable locks the household and checks it accepts changes.
func lockWritable(ctx context.Context, r Repos, householdID uuid.UUID) (domain.Household, error) {
	h, err := r.Households.Lock(ctx, householdID)
	if err != nil {
		return domain.Household{}, err
	}
	return h, h.CheckWritable()
}

// checkStore makes sure a store role names an open store of the household.
func (s *Service) checkStore(ctx context.Context, householdID uuid.UUID, a domain.Assignment) error {
	if a.Role() == kernel.RoleOwner {
		return nil
	}
	st, err := s.stores.Store(ctx, householdID, a.StoreID())
	switch {
	case errors.Is(err, ErrNotFound):
		return domain.ErrStoreNotFound
	case err != nil:
		return err
	case st.Closed:
		return domain.ErrStoreClosed
	}
	return nil
}

// membershipAudit is what the log keeps of a membership: no personal data
// beyond the ids.
func membershipAudit(m domain.MembershipState) map[string]any {
	v := map[string]any{"userId": m.UserID, "role": m.Assignment.Role().String(), "status": "ACTIVE"}
	if m.Assignment.Role() != kernel.RoleOwner {
		v["storeId"] = m.Assignment.StoreID()
	}
	if m.Status == domain.MembershipStatusRevoked {
		v["status"] = "REVOKED"
	}
	return v
}

func recordMembership(ctx context.Context, r Repos, actor uuid.UUID, action string, before, after *domain.MembershipState) error {
	e := audit.Entry{ActorID: actor, Action: action, TargetType: "membership"}
	for _, m := range []*domain.MembershipState{after, before} {
		if m != nil {
			e.HouseholdID, e.StoreID, e.TargetID = m.HouseholdID, m.Assignment.StoreID(), m.ID
		}
	}
	if before != nil {
		e.Before = membershipAudit(*before)
	}
	if after != nil {
		e.After = membershipAudit(*after)
	}
	return r.Audit.Record(ctx, e)
}

// Members lists the household's members (UC-04).
func (s *Service) Members(ctx context.Context, scope tenant.Scope) ([]Member, error) {
	if err := canManage(scope); err != nil {
		return nil, err
	}
	var members []Member
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		var err error
		members, err = r.Memberships.Members(ctx, scope.HouseholdID)
		return err
	})
	return members, err
}

// AddMembershipCommand is the input of AddMembership.
type AddMembershipCommand struct {
	UserID  uuid.UUID
	Role    kernel.Role
	StoreID uuid.UUID
}

// AddMembership gives an existing member another role (UC-03). Only people
// already in the household can be found this way; others need an invitation.
func (s *Service) AddMembership(ctx context.Context, scope tenant.Scope, cmd AddMembershipCommand) (domain.MembershipState, error) {
	if err := canManage(scope); err != nil {
		return domain.MembershipState{}, err
	}
	a, err := domain.NewAssignment(cmd.Role, cmd.StoreID)
	if err != nil {
		return domain.MembershipState{}, err
	}
	if err := s.checkStore(ctx, scope.HouseholdID, a); err != nil {
		return domain.MembershipState{}, err
	}
	m := domain.NewMembership(kernel.NewID(), scope.HouseholdID, cmd.UserID, a, s.clock.Now())
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := lockWritable(ctx, r, scope.HouseholdID); err != nil {
			return err
		}
		held, err := r.Memberships.OfUser(ctx, scope.HouseholdID, cmd.UserID)
		if err != nil {
			return err
		}
		if len(held) == 0 {
			return domain.ErrMemberNotFound
		}
		if err := domain.CheckCanAssign(held, a); err != nil {
			return err
		}
		if err := r.Memberships.Create(ctx, m); err != nil {
			return err
		}
		state := m.State()
		return recordMembership(ctx, r, scope.UserID, "membership.created", nil, &state)
	})
	if err != nil {
		return domain.MembershipState{}, err
	}
	return m.State(), nil
}

// RevokeMembership ends one role (UC-04). It takes effect at the user's next
// request, because the tenant middleware reads memberships every time.
func (s *Service) RevokeMembership(ctx context.Context, scope tenant.Scope, membershipID uuid.UUID) error {
	if err := canManage(scope); err != nil {
		return err
	}
	return s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := lockWritable(ctx, r, scope.HouseholdID); err != nil {
			return err
		}
		m, err := r.Memberships.GetForUpdate(ctx, scope.HouseholdID, membershipID)
		if errors.Is(err, ErrNotFound) {
			return domain.ErrMemberNotFound
		}
		if err != nil {
			return err
		}
		return s.revoke(ctx, r, scope, []domain.Membership{m})
	})
}

// RemoveMember ends every role of a person in the household (UC-04).
func (s *Service) RemoveMember(ctx context.Context, scope tenant.Scope, userID uuid.UUID) error {
	if err := canManage(scope); err != nil {
		return err
	}
	return s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := lockWritable(ctx, r, scope.HouseholdID); err != nil {
			return err
		}
		held, err := r.Memberships.OfUser(ctx, scope.HouseholdID, userID)
		if err != nil {
			return err
		}
		if len(held) == 0 {
			return domain.ErrMemberNotFound
		}
		return s.revoke(ctx, r, scope, held)
	})
}

// revoke ends memberships while keeping at least one owner (BR-36). The
// household must be locked.
func (s *Service) revoke(ctx context.Context, r Repos, scope tenant.Scope, ms []domain.Membership) error {
	owners := 0
	for i := range ms {
		if ms[i].State().Assignment.Role() == kernel.RoleOwner && ms[i].Active() {
			owners++
		}
	}
	if owners > 0 {
		active, err := r.Memberships.CountOwners(ctx, scope.HouseholdID)
		if err != nil {
			return err
		}
		if err := domain.CheckCanRevokeOwners(active, owners); err != nil {
			return err
		}
	}
	now := s.clock.Now()
	for i := range ms {
		before := ms[i].State()
		if err := ms[i].Revoke(scope.UserID, now); err != nil {
			return err
		}
		if err := r.Memberships.Revoke(ctx, ms[i]); err != nil {
			return err
		}
		after := ms[i].State()
		if err := recordMembership(ctx, r, scope.UserID, "membership.revoked", &before, &after); err != nil {
			return err
		}
	}
	return nil
}
