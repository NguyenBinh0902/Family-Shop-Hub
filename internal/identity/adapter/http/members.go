package http

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/identity/app"
	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/auth"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/tenant"
)

// scope returns the scope resolved by the tenant middleware. Its absence on a
// household route is a wiring bug, reported as a server error.
func scope(ctx context.Context) (tenant.Scope, error) {
	s, ok := tenant.ScopeFrom(ctx)
	if !ok {
		return tenant.Scope{}, errNoScope
	}
	return s, nil
}

type wiringError string

func (e wiringError) Error() string { return string(e) }

const errNoScope = wiringError("identity http: household route without tenant scope")

// assignment converts the API's role and optional store.
func assignment(role httpapi.Role, storeID *uuid.UUID) (kernel.Role, uuid.UUID, error) {
	r, ok := kernel.ParseRole(string(role))
	if !ok {
		return 0, uuid.Nil, kernel.NewValidationError(kernel.FieldError{Field: "role", Message: "Vai trò không hợp lệ"})
	}
	if storeID == nil {
		return r, uuid.Nil, nil
	}
	return r, *storeID, nil
}

func storeRef(a domain.Assignment) *uuid.UUID {
	if a.Role() == kernel.RoleOwner {
		return nil
	}
	id := a.StoreID()
	return &id
}

func toMemberRole(m domain.MembershipState) httpapi.MemberRole {
	return httpapi.MemberRole{
		Id: m.ID, Role: httpapi.Role(m.Assignment.Role().String()), StoreId: storeRef(m.Assignment), CreatedAt: m.CreatedAt,
	}
}

func toInvitation(i domain.InvitationState) httpapi.Invitation {
	return httpapi.Invitation{
		Id: i.ID, Role: httpapi.Role(i.Assignment.Role().String()), StoreId: storeRef(i.Assignment),
		CreatedAt: i.CreatedAt, ExpiresAt: i.ExpiresAt,
	}
}

// ListMembers implements UC-04.
func (h *Handler) ListMembers(ctx context.Context, _ httpapi.ListMembersRequestObject) (httpapi.ListMembersResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	members, err := h.svc.Members(ctx, sc)
	if err != nil {
		return nil, err
	}
	out := httpapi.ListMembers200JSONResponse{}
	for _, m := range members {
		dto := httpapi.Member{UserId: m.UserID, DisplayName: m.DisplayName, Phone: m.Phone.String(), Roles: []httpapi.MemberRole{}}
		for _, r := range m.Roles {
			dto.Roles = append(dto.Roles, toMemberRole(r))
		}
		out = append(out, dto)
	}
	return out, nil
}

// AddMembership implements UC-03.
func (h *Handler) AddMembership(ctx context.Context, req httpapi.AddMembershipRequestObject) (httpapi.AddMembershipResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	role, store, err := assignment(req.Body.Role, req.Body.StoreId)
	if err != nil {
		return nil, err
	}
	m, err := h.svc.AddMembership(ctx, sc, app.AddMembershipCommand{UserID: req.Body.UserId, Role: role, StoreID: store})
	if err != nil {
		return nil, err
	}
	return httpapi.AddMembership201JSONResponse(toMemberRole(m)), nil
}

// RevokeMembership implements UC-04.
func (h *Handler) RevokeMembership(ctx context.Context, req httpapi.RevokeMembershipRequestObject) (httpapi.RevokeMembershipResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.RevokeMembership(ctx, sc, req.MembershipId); err != nil {
		return nil, err
	}
	return httpapi.RevokeMembership204Response{}, nil
}

// RemoveMember implements UC-04.
func (h *Handler) RemoveMember(ctx context.Context, req httpapi.RemoveMemberRequestObject) (httpapi.RemoveMemberResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.RemoveMember(ctx, sc, req.UserId); err != nil {
		return nil, err
	}
	return httpapi.RemoveMember204Response{}, nil
}

// ListInvitations returns pending invitations.
func (h *Handler) ListInvitations(ctx context.Context, _ httpapi.ListInvitationsRequestObject) (httpapi.ListInvitationsResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	pending, err := h.svc.PendingInvitations(ctx, sc)
	if err != nil {
		return nil, err
	}
	out := httpapi.ListInvitations200JSONResponse{}
	for _, i := range pending {
		out = append(out, toInvitation(i))
	}
	return out, nil
}

// CreateInvitation implements UC-03.
func (h *Handler) CreateInvitation(ctx context.Context, req httpapi.CreateInvitationRequestObject) (httpapi.CreateInvitationResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	role, store, err := assignment(req.Body.Role, req.Body.StoreId)
	if err != nil {
		return nil, err
	}
	created, err := h.svc.CreateInvitation(ctx, sc, role, store)
	if err != nil {
		return nil, err
	}
	i := toInvitation(created.Invitation)
	return httpapi.CreateInvitation201JSONResponse{
		Id: i.Id, Role: i.Role, StoreId: i.StoreId, CreatedAt: i.CreatedAt, ExpiresAt: i.ExpiresAt, Code: created.Code,
	}, nil
}

// RevokeInvitation implements UC-04.
func (h *Handler) RevokeInvitation(ctx context.Context, req httpapi.RevokeInvitationRequestObject) (httpapi.RevokeInvitationResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.RevokeInvitation(ctx, sc, req.InvitationId); err != nil {
		return nil, err
	}
	return httpapi.RevokeInvitation204Response{}, nil
}

// LookupInvitation implements UC-03.
func (h *Handler) LookupInvitation(ctx context.Context, req httpapi.LookupInvitationRequestObject) (httpapi.LookupInvitationResponseObject, error) {
	p, err := h.svc.LookupInvitation(ctx, req.Body.Code)
	if err != nil {
		return nil, err
	}
	out := httpapi.LookupInvitation200JSONResponse{
		HouseholdName: p.HouseholdName, Role: httpapi.Role(p.Assignment.Role().String()), ExpiresAt: p.ExpiresAt,
	}
	if p.StoreName != "" {
		out.StoreName = &p.StoreName
	}
	return out, nil
}

// AcceptInvitation implements UC-03.
func (h *Handler) AcceptInvitation(ctx context.Context, req httpapi.AcceptInvitationRequestObject) (httpapi.AcceptInvitationResponseObject, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	householdID, err := h.svc.AcceptInvitation(ctx, p.UserID, req.Body.Code)
	if err != nil {
		return nil, err
	}
	return httpapi.AcceptInvitation200JSONResponse{HouseholdId: householdID}, nil
}
