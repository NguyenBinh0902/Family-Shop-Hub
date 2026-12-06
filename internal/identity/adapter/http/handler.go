// Package http adapts the identity use cases to the generated API.
package http

import (
	"context"

	"familyshop-hub/internal/identity/app"
	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/auth"
	"familyshop-hub/internal/platform/httpapi"
)

// Handler serves the identity endpoints.
type Handler struct {
	svc     *app.Service
	cookies auth.Cookies
}

// NewHandler returns a Handler.
func NewHandler(svc *app.Service, cookies auth.Cookies) *Handler {
	return &Handler{svc: svc, cookies: cookies}
}

// Register implements UC-01, and UC-03 for people without an account.
func (h *Handler) Register(ctx context.Context, req httpapi.RegisterRequestObject) (httpapi.RegisterResponseObject, error) {
	res, err := h.svc.Register(ctx, app.RegisterCommand{
		Phone: req.Body.Phone, DisplayName: req.Body.DisplayName, Password: req.Body.Password,
		HouseholdName: req.Body.HouseholdName, InvitationCode: req.Body.InvitationCode,
	})
	if err != nil {
		return nil, err
	}
	return httpapi.Register201JSONResponse{
		Body:    toUser(res.User),
		Headers: httpapi.Register201ResponseHeaders{SetCookie: h.cookies.Session(res.Token).String()},
	}, nil
}

// Login implements UC-02.
func (h *Handler) Login(ctx context.Context, req httpapi.LoginRequestObject) (httpapi.LoginResponseObject, error) {
	res, err := h.svc.Login(ctx, req.Body.Phone, req.Body.Password)
	if err != nil {
		return nil, err
	}
	return httpapi.Login200JSONResponse{
		Body:    toUser(res.User),
		Headers: httpapi.Login200ResponseHeaders{SetCookie: h.cookies.Session(res.Token).String()},
	}, nil
}

// GetAuthConfig tells the login page what it may offer.
func (h *Handler) GetAuthConfig(context.Context, httpapi.GetAuthConfigRequestObject) (httpapi.GetAuthConfigResponseObject, error) {
	return httpapi.GetAuthConfig200JSONResponse{PasswordResetEnabled: h.svc.PasswordResetEnabled()}, nil
}

// RequestPasswordReset implements UC-02.
func (h *Handler) RequestPasswordReset(ctx context.Context, req httpapi.RequestPasswordResetRequestObject) (httpapi.RequestPasswordResetResponseObject, error) {
	if err := h.svc.RequestPasswordReset(ctx, req.Body.Phone); err != nil {
		return nil, err
	}
	return httpapi.RequestPasswordReset202Response{}, nil
}

// ConfirmPasswordReset implements UC-02.
func (h *Handler) ConfirmPasswordReset(ctx context.Context, req httpapi.ConfirmPasswordResetRequestObject) (httpapi.ConfirmPasswordResetResponseObject, error) {
	res, err := h.svc.ResetPassword(ctx, app.ResetPasswordCommand{
		Phone: req.Body.Phone, Code: req.Body.Code, NewPassword: req.Body.NewPassword,
	})
	if err != nil {
		return nil, err
	}
	return httpapi.ConfirmPasswordReset200JSONResponse{
		Body:    toUser(res.User),
		Headers: httpapi.ConfirmPasswordReset200ResponseHeaders{SetCookie: h.cookies.Session(res.Token).String()},
	}, nil
}

// Logout implements UC-02.
func (h *Handler) Logout(ctx context.Context, _ httpapi.LogoutRequestObject) (httpapi.LogoutResponseObject, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	if err := h.svc.Logout(ctx, p); err != nil {
		return nil, err
	}
	return httpapi.Logout204Response{
		Headers: httpapi.Logout204ResponseHeaders{SetCookie: h.cookies.Cleared().String()},
	}, nil
}

// GetMe returns the logged-in user and their households.
func (h *Handler) GetMe(ctx context.Context, _ httpapi.GetMeRequestObject) (httpapi.GetMeResponseObject, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	me, err := h.svc.Me(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	// Non-nil, so a user without households gets [] instead of null.
	households := []httpapi.MyHousehold{}
	for _, m := range me.Memberships {
		// Memberships come grouped by household.
		if n := len(households); n == 0 || households[n-1].Id != m.HouseholdID {
			households = append(households, httpapi.MyHousehold{
				Id: m.HouseholdID, Name: m.HouseholdName, Suspended: m.HouseholdStatus != domain.HouseholdStatusActive,
			})
		}
		last := &households[len(households)-1]
		dto := httpapi.MyMembership{Id: m.ID, Role: httpapi.Role(m.Assignment.Role().String())}
		if store := m.Assignment.StoreID(); m.Assignment.Role() != kernel.RoleOwner {
			dto.StoreId = &store
		}
		last.Memberships = append(last.Memberships, dto)
	}
	for i := range households {
		households[i].Stores = []httpapi.MyStore{}
		for _, st := range me.Stores {
			if st.HouseholdID == households[i].Id {
				households[i].Stores = append(households[i].Stores, httpapi.MyStore{
					Id: st.ID, Name: st.Name, Color: httpapi.StoreColor(st.Color),
					Status: httpapi.StoreStatus(st.Status), Role: httpapi.Role(st.Role.String()),
				})
			}
		}
	}
	return httpapi.GetMe200JSONResponse{User: toUser(me.User), Households: households}, nil
}

func toUser(u domain.UserState) httpapi.User {
	return httpapi.User{Id: u.ID, Phone: u.Phone.String(), DisplayName: u.DisplayName}
}
