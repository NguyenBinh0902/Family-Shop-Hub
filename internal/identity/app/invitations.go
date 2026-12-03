package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/tenant"
)

// CreatedInvitation is a new invitation and its code. The code exists only
// here: the database keeps its hash.
type CreatedInvitation struct {
	Invitation domain.InvitationState
	Code       string
}

// CreateInvitation invites someone with a single-use link (UC-03).
func (s *Service) CreateInvitation(ctx context.Context, scope tenant.Scope, role kernel.Role, storeID uuid.UUID) (CreatedInvitation, error) {
	if err := canManage(scope); err != nil {
		return CreatedInvitation{}, err
	}
	a, err := domain.NewAssignment(role, storeID)
	if err != nil {
		return CreatedInvitation{}, err
	}
	if err := s.checkStore(ctx, scope.HouseholdID, a); err != nil {
		return CreatedInvitation{}, err
	}
	code, hash, err := domain.NewToken(s.random)
	if err != nil {
		return CreatedInvitation{}, err
	}
	inv := domain.NewInvitation(kernel.NewID(), scope.HouseholdID, a, hash, scope.UserID, s.clock.Now())

	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		h, err := lockWritable(ctx, r, scope.HouseholdID)
		if err != nil {
			return err
		}
		members, err := r.Memberships.CountMembers(ctx, scope.HouseholdID)
		if err != nil {
			return err
		}
		if err := h.CheckCanInvite(members); err != nil {
			return err
		}
		if err := r.Invitations.Create(ctx, inv); err != nil {
			return err
		}
		return recordInvitation(ctx, r, scope.UserID, "invitation.created", inv.State())
	})
	if err != nil {
		return CreatedInvitation{}, err
	}
	return CreatedInvitation{Invitation: inv.State(), Code: code}, nil
}

func recordInvitation(ctx context.Context, r Repos, actor uuid.UUID, action string, i domain.InvitationState) error {
	after := map[string]any{"role": i.Assignment.Role().String(), "expiresAt": i.ExpiresAt}
	if i.Assignment.Role() != kernel.RoleOwner {
		after["storeId"] = i.Assignment.StoreID()
	}
	return r.Audit.Record(ctx, audit.Entry{
		HouseholdID: i.HouseholdID, StoreID: i.Assignment.StoreID(), ActorID: actor,
		Action: action, TargetType: "invitation", TargetID: i.ID, After: after,
	})
}

// PendingInvitations lists invitations that can still be accepted.
func (s *Service) PendingInvitations(ctx context.Context, scope tenant.Scope) ([]domain.InvitationState, error) {
	if err := canManage(scope); err != nil {
		return nil, err
	}
	var out []domain.InvitationState
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		pending, err := r.Invitations.Pending(ctx, scope.HouseholdID, s.clock.Now())
		for i := range pending {
			out = append(out, pending[i].State())
		}
		return err
	})
	return out, err
}

// RevokeInvitation withdraws a pending invitation (UC-04).
func (s *Service) RevokeInvitation(ctx context.Context, scope tenant.Scope, id uuid.UUID) error {
	if err := canManage(scope); err != nil {
		return err
	}
	return s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		inv, err := r.Invitations.ByIDForUpdate(ctx, scope.HouseholdID, id)
		if errors.Is(err, ErrNotFound) {
			return domain.ErrInvitationNotFound
		}
		if err != nil {
			return err
		}
		if err := inv.Revoke(s.clock.Now()); err != nil {
			return err
		}
		if err := r.Invitations.Save(ctx, inv); err != nil {
			return err
		}
		return recordInvitation(ctx, r, scope.UserID, "invitation.revoked", inv.State())
	})
}

// InvitationPreview is what an invitee sees before accepting. It names the
// household and the role, nobody in it.
type InvitationPreview struct {
	HouseholdName string
	Assignment    domain.Assignment
	StoreName     string
	ExpiresAt     time.Time
}

// findInvitation resolves a code to its household.
func (s *Service) findInvitation(ctx context.Context, code string) (domain.TokenHash, uuid.UUID, error) {
	hash, ok := domain.HashToken(code)
	if !ok {
		return domain.TokenHash{}, uuid.Nil, domain.ErrInvitationNotFound
	}
	var householdID uuid.UUID
	err := s.tx.InSystemTx(ctx, func(ctx context.Context, r Repos) error {
		var err error
		householdID, err = r.Invitations.HouseholdOf(ctx, hash)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return domain.TokenHash{}, uuid.Nil, domain.ErrInvitationNotFound
	}
	return hash, householdID, err
}

// LookupInvitation shows an invitation to whoever holds its code (UC-03).
func (s *Service) LookupInvitation(ctx context.Context, code string) (InvitationPreview, error) {
	hash, householdID, err := s.findInvitation(ctx, code)
	if err != nil {
		return InvitationPreview{}, err
	}
	var p InvitationPreview
	// InTx rather than InReadTx: the invitation query locks its row.
	err = s.tx.InTx(ctx, householdID, func(ctx context.Context, r Repos) error {
		inv, err := r.Invitations.ByCodeForUpdate(ctx, householdID, hash)
		if err != nil {
			return err
		}
		if err := inv.CheckOpen(s.clock.Now()); err != nil {
			return err
		}
		h, err := r.Households.Get(ctx, householdID)
		if err != nil {
			return err
		}
		st := inv.State()
		p = InvitationPreview{HouseholdName: h.State().Name, Assignment: st.Assignment, ExpiresAt: st.ExpiresAt}
		return nil
	})
	if err != nil {
		return InvitationPreview{}, err
	}
	if p.Assignment.Role() != kernel.RoleOwner {
		st, err := s.stores.Store(ctx, householdID, p.Assignment.StoreID())
		if err != nil && !errors.Is(err, ErrNotFound) {
			return InvitationPreview{}, err
		}
		p.StoreName = st.Name
	}
	return p, nil
}

// AcceptInvitation lets the logged-in user join with a code (UC-03).
func (s *Service) AcceptInvitation(ctx context.Context, userID uuid.UUID, code string) (uuid.UUID, error) {
	hash, householdID, err := s.findInvitation(ctx, code)
	if err != nil {
		return uuid.Nil, err
	}
	err = s.tx.InTx(ctx, householdID, func(ctx context.Context, r Repos) error {
		return s.accept(ctx, r, householdID, hash, userID, s.clock.Now())
	})
	return householdID, err
}

// accept uses up the invitation and creates the membership. It runs in a
// transaction of the invitation's household.
func (s *Service) accept(ctx context.Context, r Repos, householdID uuid.UUID, hash domain.TokenHash, userID uuid.UUID, now time.Time) error {
	h, err := lockWritable(ctx, r, householdID)
	if err != nil {
		return err
	}
	inv, err := r.Invitations.ByCodeForUpdate(ctx, householdID, hash)
	if err != nil {
		return err
	}
	if err := inv.CheckOpen(now); err != nil {
		return err
	}
	a := inv.State().Assignment
	// The store may have closed since the invitation was sent.
	if err := s.checkStore(ctx, householdID, a); err != nil {
		return err
	}
	held, err := r.Memberships.OfUser(ctx, householdID, userID)
	if err != nil {
		return err
	}
	if err := domain.CheckCanAssign(held, a); err != nil {
		return err
	}
	members, err := r.Memberships.CountMembers(ctx, householdID)
	if err != nil {
		return err
	}
	if err := h.CheckCanAdd(members, len(held) > 0); err != nil {
		return err
	}
	if err := inv.Accept(userID, now); err != nil {
		return err
	}
	if err := r.Invitations.Save(ctx, inv); err != nil {
		return err
	}
	m := domain.NewMembership(kernel.NewID(), householdID, userID, a, now)
	if err := r.Memberships.Create(ctx, m); err != nil {
		return err
	}
	state := m.State()
	return recordMembership(ctx, r, userID, "membership.created", nil, &state)
}
