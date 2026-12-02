// Package postgres implements the identity repositories with sqlc.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"familyshop-hub/internal/identity/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/identity/app"
	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
)

// NewRepos builds every repository on tx.
func NewRepos(tx pgx.Tx, clock kernel.Clock) app.Repos {
	q := sqlcgen.New(tx)
	return app.Repos{
		Users:         users{q},
		Sessions:      sessions{q},
		LoginAttempts: loginAttempts{q},
		OTPs:          otps{q},
		Households:    households{q},
		Memberships:   memberships{q},
		Invitations:   invitations{q},
		Audit:         audit.NewWriter(tx, clock),
	}
}

// wrap adds context to err and translates "no rows" for the app layer.
func wrap(op string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("%s: %w", op, app.ErrNotFound)
	default:
		return fmt.Errorf("%s: %w", op, err)
	}
}

func violates(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

// statusOf finds the domain status of a database code. The maps below list
// every valid status; writing any other one yields "", which fails a CHECK.
func statusOf[S comparable](codes map[S]string, code string) (S, error) {
	for s, c := range codes {
		if c == code {
			return s, nil
		}
	}
	var zero S
	return zero, fmt.Errorf("unknown %T code %q in database", zero, code)
}

var (
	userStatus       = map[domain.UserStatus]string{domain.UserStatusActive: "ACTIVE", domain.UserStatusDisabled: "DISABLED"}
	householdStatus  = map[domain.HouseholdStatus]string{domain.HouseholdStatusActive: "ACTIVE", domain.HouseholdStatusSuspended: "SUSPENDED"}
	membershipStatus = map[domain.MembershipStatus]string{domain.MembershipStatusActive: "ACTIVE", domain.MembershipStatusRevoked: "REVOKED"}
)

type users struct{ q *sqlcgen.Queries }

func (r users) Create(ctx context.Context, u domain.User) error {
	s := u.State()
	err := r.q.CreateUser(ctx, sqlcgen.CreateUserParams{
		ID: s.ID, Phone: s.Phone.String(), DisplayName: s.DisplayName,
		PasswordHash: s.PasswordHash, Status: userStatus[s.Status], CreatedAt: s.CreatedAt,
	})
	if violates(err, "users_phone_key") {
		return domain.ErrPhoneTaken
	}
	return wrap("create user", err)
}

func (r users) ByPhone(ctx context.Context, phone kernel.Phone) (domain.User, error) {
	row, err := r.q.GetUserByPhone(ctx, phone.String())
	if err != nil {
		return domain.User{}, wrap("get user by phone", err)
	}
	return toUser(row)
}

func (r users) ByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	row, err := r.q.GetUserByID(ctx, id)
	if err != nil {
		return domain.User{}, wrap("get user", err)
	}
	return toUser(row)
}

func (r users) SetPassword(ctx context.Context, id uuid.UUID, hash string) error {
	n, err := r.q.UpdatePassword(ctx, sqlcgen.UpdatePasswordParams{ID: id, PasswordHash: hash})
	if err == nil && n != 1 {
		err = pgx.ErrNoRows
	}
	return wrap("set password", err)
}

func toUser(row sqlcgen.User) (domain.User, error) {
	status, err := statusOf(userStatus, row.Status)
	return domain.RestoreUser(domain.UserState{
		ID: row.ID, Phone: kernel.Phone(row.Phone), DisplayName: row.DisplayName,
		PasswordHash: row.PasswordHash, Status: status, CreatedAt: row.CreatedAt,
	}), err
}

type sessions struct{ q *sqlcgen.Queries }

func (r sessions) Create(ctx context.Context, s domain.Session) error {
	return wrap("create session", r.q.CreateSession(ctx, sqlcgen.CreateSessionParams{
		TokenHash: s.TokenHash[:], UserID: s.UserID, CreatedAt: s.CreatedAt, LastSeenAt: s.LastSeenAt, ExpiresAt: s.ExpiresAt,
	}))
}

func (r sessions) Active(ctx context.Context, hash domain.TokenHash, now time.Time) (domain.Session, error) {
	row, err := r.q.GetActiveSession(ctx, sqlcgen.GetActiveSessionParams{TokenHash: hash[:], Now: now})
	return domain.Session{
		TokenHash: hash, UserID: row.UserID, CreatedAt: row.CreatedAt, LastSeenAt: row.LastSeenAt, ExpiresAt: row.ExpiresAt,
	}, wrap("get session", err)
}

func (r sessions) Touch(ctx context.Context, s domain.Session) error {
	return wrap("touch session", r.q.TouchSession(ctx, sqlcgen.TouchSessionParams{
		TokenHash: s.TokenHash[:], LastSeenAt: s.LastSeenAt, ExpiresAt: s.ExpiresAt,
	}))
}

func (r sessions) Revoke(ctx context.Context, hash domain.TokenHash, now time.Time) error {
	return wrap("revoke session", r.q.RevokeSession(ctx, sqlcgen.RevokeSessionParams{Now: now, TokenHash: hash[:]}))
}

func (r sessions) RevokeAll(ctx context.Context, userID uuid.UUID, now time.Time) error {
	return wrap("revoke all sessions", r.q.RevokeAllSessions(ctx, sqlcgen.RevokeAllSessionsParams{Now: now, UserID: userID}))
}

type otps struct{ q *sqlcgen.Queries }

func (r otps) Create(ctx context.Context, o domain.OTP) error {
	s := o.State()
	return wrap("create otp", r.q.CreateOTP(ctx, sqlcgen.CreateOTPParams{
		ID: s.ID, Phone: s.Phone.String(), CodeHash: s.CodeHash, CreatedAt: s.CreatedAt, ExpiresAt: s.ExpiresAt,
	}))
}

func (r otps) Latest(ctx context.Context, phone kernel.Phone) (domain.OTP, error) {
	row, err := r.q.LatestOTPForUpdate(ctx, phone.String())
	return domain.RestoreOTP(domain.OTPState{
		ID: row.ID, Phone: kernel.Phone(row.Phone), CodeHash: row.CodeHash, CreatedAt: row.CreatedAt,
		ExpiresAt: row.ExpiresAt, Attempts: int(row.Attempts), UsedAt: row.UsedAt,
	}), wrap("get latest otp", err)
}

func (r otps) CountSince(ctx context.Context, phone kernel.Phone, since time.Time) (int, error) {
	n, err := r.q.CountOTPsSince(ctx, sqlcgen.CountOTPsSinceParams{Phone: phone.String(), Since: since})
	return int(n), wrap("count otps", err)
}

func (r otps) Save(ctx context.Context, o domain.OTP) error {
	s := o.State()
	return wrap("save otp", r.q.SaveOTP(ctx, sqlcgen.SaveOTPParams{ID: s.ID, Attempts: int32(s.Attempts), UsedAt: s.UsedAt}))
}

type loginAttempts struct{ q *sqlcgen.Queries }

func (r loginAttempts) Lock(ctx context.Context, phone kernel.Phone) (domain.LoginGuard, error) {
	if err := r.q.EnsureLoginAttempts(ctx, phone.String()); err != nil {
		return domain.LoginGuard{}, wrap("ensure login attempts", err)
	}
	row, err := r.q.LockLoginAttempts(ctx, phone.String())
	return domain.RestoreLoginGuard(domain.LoginGuardState{FailedAt: row.FailedAt, LockedUntil: row.LockedUntil}),
		wrap("lock login attempts", err)
}

func (r loginAttempts) Save(ctx context.Context, phone kernel.Phone, g domain.LoginGuard) error {
	s := g.State()
	if s.FailedAt == nil {
		s.FailedAt = []time.Time{} // a nil slice would be stored as NULL
	}
	return wrap("save login attempts", r.q.SaveLoginAttempts(ctx, sqlcgen.SaveLoginAttemptsParams{
		Phone: phone.String(), FailedAt: s.FailedAt, LockedUntil: s.LockedUntil,
	}))
}

type households struct{ q *sqlcgen.Queries }

func (r households) Create(ctx context.Context, h domain.Household) error {
	s := h.State()
	return wrap("create household", r.q.CreateHousehold(ctx, sqlcgen.CreateHouseholdParams{
		ID: s.ID, Name: s.Name, PlanCode: s.PlanCode, MaxStores: int32(s.MaxStores), MaxMembers: int32(s.MaxMembers),
		Status: householdStatus[s.Status], CreatedAt: s.CreatedAt,
	}))
}

func (r households) Get(ctx context.Context, id uuid.UUID) (domain.Household, error) {
	row, err := r.q.GetHousehold(ctx, id)
	if err != nil {
		return domain.Household{}, wrap("get household", err)
	}
	return toHousehold(row)
}

func (r households) Lock(ctx context.Context, id uuid.UUID) (domain.Household, error) {
	row, err := r.q.LockHousehold(ctx, id)
	if err != nil {
		return domain.Household{}, wrap("lock household", err)
	}
	return toHousehold(row)
}

func toHousehold(row sqlcgen.Household) (domain.Household, error) {
	status, err := statusOf(householdStatus, row.Status)
	return domain.RestoreHousehold(domain.HouseholdState{
		ID: row.ID, Name: row.Name, PlanCode: row.PlanCode, MaxStores: int(row.MaxStores),
		MaxMembers: int(row.MaxMembers), Status: status, CreatedAt: row.CreatedAt,
	}), err
}

type memberships struct{ q *sqlcgen.Queries }

func (r memberships) Create(ctx context.Context, m domain.Membership) error {
	s := m.State()
	return wrap("create membership", r.q.CreateMembership(ctx, sqlcgen.CreateMembershipParams{
		ID: s.ID, HouseholdID: s.HouseholdID, UserID: s.UserID, StoreID: nullable(s.Assignment.StoreID()),
		Role: s.Assignment.Role().String(), Status: membershipStatus[s.Status], CreatedAt: s.CreatedAt,
	}))
}

func (r memberships) GetForUpdate(ctx context.Context, householdID, id uuid.UUID) (domain.Membership, error) {
	row, err := r.q.GetMembershipForUpdate(ctx, sqlcgen.GetMembershipForUpdateParams{HouseholdID: householdID, ID: id})
	if err != nil {
		return domain.Membership{}, wrap("get membership", err)
	}
	return toMembership(row)
}

func (r memberships) OfUser(ctx context.Context, householdID, userID uuid.UUID) ([]domain.Membership, error) {
	rows, err := r.q.ListMembershipsOfUser(ctx, sqlcgen.ListMembershipsOfUserParams{HouseholdID: householdID, UserID: userID})
	if err != nil {
		return nil, wrap("list memberships of user", err)
	}
	out := make([]domain.Membership, 0, len(rows))
	for _, row := range rows {
		m, err := toMembership(row)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (r memberships) Members(ctx context.Context, householdID uuid.UUID) ([]app.Member, error) {
	rows, err := r.q.ListMembers(ctx, householdID)
	if err != nil {
		return nil, wrap("list members", err)
	}
	var out []app.Member
	for _, row := range rows {
		a, err := toAssignment(row.Role, row.StoreID)
		if err != nil {
			return nil, err
		}
		// Rows come ordered by user.
		if n := len(out); n == 0 || out[n-1].UserID != row.UserID {
			out = append(out, app.Member{UserID: row.UserID, DisplayName: row.DisplayName, Phone: kernel.Phone(row.Phone)})
		}
		last := &out[len(out)-1]
		last.Roles = append(last.Roles, domain.MembershipState{
			ID: row.ID, HouseholdID: householdID, UserID: row.UserID, Assignment: a,
			Status: domain.MembershipStatusActive, CreatedAt: row.CreatedAt,
		})
	}
	return out, nil
}

func (r memberships) Revoke(ctx context.Context, m domain.Membership) error {
	s := m.State()
	if s.RevokedAt == nil {
		return fmt.Errorf("revoke membership %s: not revoked in the domain", s.ID)
	}
	n, err := r.q.RevokeMembership(ctx, sqlcgen.RevokeMembershipParams{
		HouseholdID: s.HouseholdID, ID: s.ID, RevokedAt: s.RevokedAt, RevokedBy: &s.RevokedBy,
	})
	if err == nil && n != 1 {
		err = pgx.ErrNoRows
	}
	return wrap("revoke membership", err)
}

func (r memberships) CountOwners(ctx context.Context, householdID uuid.UUID) (int, error) {
	n, err := r.q.CountActiveOwners(ctx, householdID)
	return int(n), wrap("count owners", err)
}

func (r memberships) CountMembers(ctx context.Context, householdID uuid.UUID) (int, error) {
	n, err := r.q.CountActiveMembers(ctx, householdID)
	return int(n), wrap("count members", err)
}

func toMembership(row sqlcgen.Membership) (domain.Membership, error) {
	a, err := toAssignment(row.Role, row.StoreID)
	if err != nil {
		return domain.Membership{}, err
	}
	status, err := statusOf(membershipStatus, row.Status)
	if err != nil {
		return domain.Membership{}, err
	}
	s := domain.MembershipState{
		ID: row.ID, HouseholdID: row.HouseholdID, UserID: row.UserID, Assignment: a,
		Status: status, CreatedAt: row.CreatedAt, RevokedAt: row.RevokedAt,
	}
	if row.RevokedBy != nil {
		s.RevokedBy = *row.RevokedBy
	}
	return domain.RestoreMembership(s), nil
}

var invitationStatus = map[domain.InvitationStatus]string{
	domain.InvitationStatusPending: "PENDING", domain.InvitationStatusAccepted: "ACCEPTED", domain.InvitationStatusRevoked: "REVOKED",
}

type invitations struct{ q *sqlcgen.Queries }

func (r invitations) Create(ctx context.Context, i domain.Invitation) error {
	s := i.State()
	return wrap("create invitation", r.q.CreateInvitation(ctx, sqlcgen.CreateInvitationParams{
		ID: s.ID, HouseholdID: s.HouseholdID, StoreID: nullable(s.Assignment.StoreID()), Role: s.Assignment.Role().String(),
		CodeHash: s.CodeHash[:], Status: invitationStatus[s.Status], CreatedBy: s.CreatedBy,
		CreatedAt: s.CreatedAt, ExpiresAt: s.ExpiresAt,
	}))
}

func (r invitations) HouseholdOf(ctx context.Context, hash domain.TokenHash) (uuid.UUID, error) {
	id, err := r.q.FindInvitationHousehold(ctx, hash[:])
	if err != nil {
		return uuid.Nil, wrap("find invitation household", err)
	}
	return *id, nil
}

func (r invitations) ByCodeForUpdate(ctx context.Context, householdID uuid.UUID, hash domain.TokenHash) (domain.Invitation, error) {
	row, err := r.q.GetInvitationByCodeForUpdate(ctx, sqlcgen.GetInvitationByCodeForUpdateParams{HouseholdID: householdID, CodeHash: hash[:]})
	if err != nil {
		return domain.Invitation{}, wrap("get invitation by code", err)
	}
	return toInvitation(row)
}

func (r invitations) ByIDForUpdate(ctx context.Context, householdID, id uuid.UUID) (domain.Invitation, error) {
	row, err := r.q.GetInvitationForUpdate(ctx, sqlcgen.GetInvitationForUpdateParams{HouseholdID: householdID, ID: id})
	if err != nil {
		return domain.Invitation{}, wrap("get invitation", err)
	}
	return toInvitation(row)
}

func (r invitations) Pending(ctx context.Context, householdID uuid.UUID, now time.Time) ([]domain.Invitation, error) {
	rows, err := r.q.ListPendingInvitations(ctx, sqlcgen.ListPendingInvitationsParams{HouseholdID: householdID, Now: now})
	if err != nil {
		return nil, wrap("list pending invitations", err)
	}
	out := make([]domain.Invitation, 0, len(rows))
	for _, row := range rows {
		i, err := toInvitation(row)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, nil
}

func (r invitations) Save(ctx context.Context, i domain.Invitation) error {
	s := i.State()
	n, err := r.q.SaveInvitation(ctx, sqlcgen.SaveInvitationParams{
		HouseholdID: s.HouseholdID, ID: s.ID, Status: invitationStatus[s.Status], AcceptedBy: nullable(s.AcceptedBy),
	})
	if err == nil && n != 1 {
		err = pgx.ErrNoRows
	}
	return wrap("save invitation", err)
}

func toInvitation(row sqlcgen.Invitation) (domain.Invitation, error) {
	a, err := toAssignment(row.Role, row.StoreID)
	if err != nil {
		return domain.Invitation{}, err
	}
	status, err := statusOf(invitationStatus, row.Status)
	if err != nil {
		return domain.Invitation{}, err
	}
	if len(row.CodeHash) != len(domain.TokenHash{}) {
		return domain.Invitation{}, fmt.Errorf("invitation %s: bad code hash", row.ID)
	}
	s := domain.InvitationState{
		ID: row.ID, HouseholdID: row.HouseholdID, Assignment: a, Status: status,
		CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, ExpiresAt: row.ExpiresAt,
	}
	copy(s.CodeHash[:], row.CodeHash)
	if row.AcceptedBy != nil {
		s.AcceptedBy = *row.AcceptedBy
	}
	return domain.RestoreInvitation(s), nil
}

func (r memberships) ListOwn(ctx context.Context, userID uuid.UUID) ([]app.OwnMembership, error) {
	rows, err := r.q.ListOwnMemberships(ctx, userID)
	if err != nil {
		return nil, wrap("list own memberships", err)
	}
	out := make([]app.OwnMembership, 0, len(rows))
	for _, row := range rows {
		a, err := toAssignment(row.Role, row.StoreID)
		if err != nil {
			return nil, err
		}
		status, err := statusOf(householdStatus, row.HouseholdStatus)
		if err != nil {
			return nil, err
		}
		out = append(out, app.OwnMembership{
			ID: row.ID, HouseholdID: row.HouseholdID, HouseholdName: row.HouseholdName, HouseholdStatus: status, Assignment: a,
		})
	}
	return out, nil
}

func toAssignment(role string, storeID *uuid.UUID) (domain.Assignment, error) {
	r, ok := kernel.ParseRole(role)
	if !ok {
		return domain.Assignment{}, fmt.Errorf("unknown role %q in database", role)
	}
	var store uuid.UUID
	if storeID != nil {
		store = *storeID
	}
	return domain.NewAssignment(r, store)
}

func nullable(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}
