package domain

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

func TestHousehold_BR27(t *testing.T) {
	h := NewHousehold(kernel.NewID(), "Hộ", t0)
	if s := h.State(); s.MaxMembers != 20 || s.MaxStores != 5 || s.PlanCode != "FREE" || s.Status != HouseholdStatusActive ||
		s.Name != "Hộ" || s.ID == uuid.Nil || !s.CreatedAt.Equal(t0) {
		t.Errorf("new household = %+v", s)
	}
	tests := []struct {
		members int
		already bool
		invite  bool
		add     bool
	}{
		{19, false, true, true},
		{20, false, false, false},
		{21, false, false, false},
		{20, true, false, true}, // someone already inside adds nobody
	}
	for _, tt := range tests {
		if err := h.CheckCanInvite(tt.members); (err == nil) != tt.invite || (err != nil && !errors.Is(err, ErrMemberLimit)) {
			t.Errorf("CheckCanInvite(%d) = %v", tt.members, err)
		}
		if err := h.CheckCanAdd(tt.members, tt.already); (err == nil) != tt.add || (err != nil && !errors.Is(err, ErrMemberLimit)) {
			t.Errorf("CheckCanAdd(%d, %v) = %v", tt.members, tt.already, err)
		}
	}
	small := RestoreHousehold(HouseholdState{MaxMembers: 2})
	if small.CheckCanInvite(1) != nil || small.CheckCanInvite(2) == nil {
		t.Error("the limit does not come from the household's plan")
	}
}

func TestHousehold_CheckWritable(t *testing.T) {
	for status, ok := range map[HouseholdStatus]bool{
		HouseholdStatusActive: true, HouseholdStatusSuspended: false, HouseholdStatusUnknown: false,
	} {
		err := RestoreHousehold(HouseholdState{Status: status}).CheckWritable()
		if (err == nil) != ok || (!ok && !errors.Is(err, ErrHouseholdSuspended)) {
			t.Errorf("status %d: %v", status, err)
		}
	}
}

func TestCheckCanRevokeOwners_BR36(t *testing.T) {
	tests := []struct {
		owners, revoking int
		ok               bool
	}{
		{1, 1, false}, {2, 1, true}, {2, 2, false}, {3, 2, true},
		{1, 0, true}, // revoking a store role never concerns owners
		{0, 1, false}, {0, 0, true},
	}
	for _, tt := range tests {
		err := CheckCanRevokeOwners(tt.owners, tt.revoking)
		if (err == nil) != tt.ok || (!tt.ok && !errors.Is(err, ErrLastOwner)) {
			t.Errorf("CheckCanRevokeOwners(%d, %d) = %v", tt.owners, tt.revoking, err)
		}
	}
}

func assign(t *testing.T, r kernel.Role, store uuid.UUID) Assignment {
	t.Helper()
	a, err := NewAssignment(r, store)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestNewAssignment(t *testing.T) {
	store := kernel.NewID()
	tests := []struct {
		role  kernel.Role
		store uuid.UUID
		bad   []string
	}{
		{kernel.RoleOwner, uuid.Nil, nil},
		{kernel.RoleOwner, store, []string{"storeId"}},
		{kernel.RoleManager, store, nil},
		{kernel.RoleManager, uuid.Nil, []string{"storeId"}},
		{kernel.RoleStaff, store, nil},
		{kernel.RoleStaff, uuid.Nil, []string{"storeId"}},
		{kernel.RoleUnknown, store, []string{"role"}},
		{kernel.Role(9), uuid.Nil, []string{"role"}},
	}
	for _, tt := range tests {
		a, err := NewAssignment(tt.role, tt.store)
		if got := fieldsOf(t, err); !slices.Equal(got, tt.bad) {
			t.Errorf("%s: bad fields %v, want %v", tt.role, got, tt.bad)
		}
		if err == nil && (a.Role() != tt.role || a.StoreID() != tt.store) {
			t.Errorf("%s: got %+v", tt.role, a)
		}
	}
}

func TestCheckCanAssign_UC03(t *testing.T) {
	storeA, storeB := kernel.NewID(), kernel.NewID()
	owner := assign(t, kernel.RoleOwner, uuid.Nil)
	managerA, staffA := assign(t, kernel.RoleManager, storeA), assign(t, kernel.RoleStaff, storeA)
	staffB := assign(t, kernel.RoleStaff, storeB)

	tests := []struct {
		name string
		held []Assignment
		add  Assignment
		want error
	}{
		{"newcomer", nil, staffA, nil},
		{"same role at same store", []Assignment{staffA}, staffA, ErrAlreadyMember},
		{"other role at same store", []Assignment{staffA}, managerA, ErrHasRoleAtStore},
		{"other store", []Assignment{staffA}, staffB, nil},
		{"conflict is found beyond the first", []Assignment{staffB, staffA}, staffA, ErrAlreadyMember},
		{"staff becomes owner", []Assignment{staffA}, owner, nil},
		{"owner again", []Assignment{owner}, owner, ErrAlreadyMember},
		{"owner needs no store role", []Assignment{owner}, staffA, ErrAlreadyMember},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var held []Membership
			for _, a := range tt.held {
				held = append(held, NewMembership(kernel.NewID(), kernel.NewID(), kernel.NewID(), a, t0))
			}
			if err := CheckCanAssign(held, tt.add); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			for i := range held {
				if err := held[i].Revoke(kernel.NewID(), t0); err != nil {
					t.Fatal(err)
				}
			}
			if err := CheckCanAssign(held, tt.add); err != nil {
				t.Errorf("revoked memberships still block: %v", err)
			}
		})
	}
}

func TestMembership_Revoke_UC04(t *testing.T) {
	a := assign(t, kernel.RoleStaff, kernel.NewID())
	id, household, user, by := kernel.NewID(), kernel.NewID(), kernel.NewID(), kernel.NewID()
	m := NewMembership(id, household, user, a, t0)
	if want := (MembershipState{ID: id, HouseholdID: household, UserID: user, Assignment: a,
		Status: MembershipStatusActive, CreatedAt: t0}); m.State() != want {
		t.Errorf("state = %+v", m.State())
	}
	at := t0.Add(time.Hour)
	if err := m.Revoke(by, at); err != nil {
		t.Fatal(err)
	}
	s := m.State()
	if m.Active() || s.RevokedBy != by || s.RevokedAt == nil || !s.RevokedAt.Equal(at) || s.UserID != user || s.Assignment != a {
		t.Errorf("after revoke: %+v", s)
	}
	if err := m.Revoke(user, at.Add(1)); !errors.Is(err, ErrMembershipRevoked) {
		t.Errorf("second revoke: %v", err)
	}
	if got := m.State(); got.RevokedBy != by || !got.RevokedAt.Equal(at) {
		t.Error("second revoke overwrote who revoked and when")
	}
	zero := RestoreMembership(MembershipState{})
	if zero.Active() {
		t.Error("a membership of unknown status is active")
	}
}

func TestInvitation_UC03(t *testing.T) {
	by, guest := kernel.NewID(), kernel.NewID()
	end := t0.Add(7 * 24 * time.Hour)
	accept := func(i *Invitation) { _ = i.Accept(guest, t0) }
	revoke := func(i *Invitation) { _ = i.Revoke(t0) }
	tests := []struct {
		name   string
		before func(*Invitation)
		at     time.Time
		want   error
		status InvitationStatus
	}{
		{"pending", nil, t0, nil, InvitationStatusPending},
		{"last moment", nil, end.Add(-1), nil, InvitationStatusPending},
		{"seven days old", nil, end, ErrInvitationExpired, InvitationStatusExpired},
		{"used", accept, t0, ErrInvitationUsed, InvitationStatusAccepted},
		{"used, later expired", accept, end, ErrInvitationUsed, InvitationStatusAccepted},
		{"revoked", revoke, t0, ErrInvitationRevoked, InvitationStatusRevoked},
		{"unknown status", func(i *Invitation) { *i = RestoreInvitation(InvitationState{ExpiresAt: end}) }, t0,
			ErrInvitationExpired, InvitationStatusUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fresh := func() Invitation {
				i := NewInvitation(kernel.NewID(), kernel.NewID(), assign(t, kernel.RoleOwner, uuid.Nil), TokenHash{1}, by, t0)
				if tt.before != nil {
					tt.before(&i)
				}
				return i
			}
			i := fresh()
			if got := i.Status(tt.at); got != tt.status {
				t.Errorf("Status = %d, want %d", got, tt.status)
			}
			before := i.State()
			if err := i.Accept(kernel.NewID(), tt.at); !errors.Is(err, tt.want) {
				t.Errorf("Accept = %v, want %v", err, tt.want)
			}
			if tt.want != nil && i.State() != before {
				t.Error("a refused Accept changed the invitation")
			}
			i = fresh()
			before = i.State()
			if err := i.Revoke(tt.at); !errors.Is(err, tt.want) {
				t.Errorf("Revoke = %v, want %v", err, tt.want)
			}
			if tt.want != nil && i.State() != before {
				t.Error("a refused Revoke changed the invitation")
			}
		})
	}

	i := NewInvitation(kernel.NewID(), kernel.NewID(), assign(t, kernel.RoleOwner, uuid.Nil), TokenHash{1}, by, t0)
	if s := i.State(); s.CreatedBy != by || s.CodeHash != (TokenHash{1}) || s.AcceptedBy != uuid.Nil || !s.CreatedAt.Equal(t0) {
		t.Errorf("new invitation = %+v", s)
	}
	if err := i.Accept(guest, t0); err != nil || i.State().AcceptedBy != guest {
		t.Errorf("accepted by %s, %v", i.State().AcceptedBy, err)
	}
}
