package app

import (
	"context"
	"errors"
	"unicode/utf8"

	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/auth"
)

// Login checks the password and starts a session (UC-02, NFR-12).
//
// It uses two transactions, because verifying a password is slow and must not
// hold a row lock. The second one checks the guard and the account again:
// parallel guesses may have locked the number, and a password reset may have
// replaced the password, while this request was hashing.
func (s *Service) Login(ctx context.Context, phone, password string) (LoggedIn, error) {
	number, err := kernel.ParsePhone(phone)
	if err != nil || utf8.RuneCountInString(password) > domain.MaxPasswordLength {
		return LoggedIn{}, domain.ErrInvalidCredentials
	}

	var (
		user  domain.User
		found bool
	)
	err = s.tx.InSystemTx(ctx, func(ctx context.Context, r Repos) error {
		guard, err := r.LoginAttempts.Lock(ctx, number)
		if err != nil {
			return err
		}
		if err := guard.Check(s.clock.Now()); err != nil {
			return err
		}
		user, found, err = findUser(ctx, r, number)
		return err
	})
	if err != nil {
		return LoggedIn{}, err
	}

	hash := s.dummyHash
	if found {
		hash = user.State().PasswordHash
	}
	matches, err := s.hasher.Verify(ctx, hash, password)
	if err != nil {
		return LoggedIn{}, err
	}
	token, tokenHash, err := domain.NewToken(s.random)
	if err != nil {
		return LoggedIn{}, err
	}

	ok := false
	err = s.tx.InSystemTx(ctx, func(ctx context.Context, r Repos) error {
		now := s.clock.Now()
		guard, err := r.LoginAttempts.Lock(ctx, number)
		if err != nil {
			return err
		}
		if err := guard.Check(now); err != nil {
			return err
		}
		current, exists, err := findUser(ctx, r, number)
		if err != nil {
			return err
		}
		ok = found && matches && exists && current.CanLogin() && current.State().PasswordHash == hash
		if !ok {
			// Commit the failure: returning an error here would roll it back
			// and the lockout would never happen.
			guard.Fail(now)
			return r.LoginAttempts.Save(ctx, number, guard)
		}
		guard.Reset()
		if err := r.LoginAttempts.Save(ctx, number, guard); err != nil {
			return err
		}
		return r.Sessions.Create(ctx, domain.NewSession(tokenHash, current.State().ID, now))
	})
	if err != nil {
		return LoggedIn{}, err
	}
	if !ok {
		return LoggedIn{}, domain.ErrInvalidCredentials
	}
	return LoggedIn{User: user.State(), Token: token}, nil
}

func findUser(ctx context.Context, r Repos, phone kernel.Phone) (domain.User, bool, error) {
	u, err := r.Users.ByPhone(ctx, phone)
	if errors.Is(err, ErrNotFound) {
		return domain.User{}, false, nil
	}
	return u, err == nil, err
}

// Logout revokes the current session.
func (s *Service) Logout(ctx context.Context, p auth.Principal) error {
	return s.tx.InSystemTx(ctx, func(ctx context.Context, r Repos) error {
		return r.Sessions.Revoke(ctx, p.SessionHash, s.clock.Now())
	})
}

// Authenticate implements auth.Authenticator.
func (s *Service) Authenticate(ctx context.Context, token string) (auth.Principal, error) {
	hash, ok := domain.HashToken(token)
	if !ok {
		return auth.Principal{}, auth.ErrUnauthenticated
	}
	var p auth.Principal
	err := s.tx.InSystemTx(ctx, func(ctx context.Context, r Repos) error {
		now := s.clock.Now()
		session, err := r.Sessions.Active(ctx, hash, now)
		if err != nil {
			return err
		}
		p = auth.Principal{UserID: session.UserID, SessionHash: hash}
		touched, changed := session.Touch(now)
		if !changed {
			return nil
		}
		p.Renewed = true
		return r.Sessions.Touch(ctx, touched)
	})
	if errors.Is(err, ErrNotFound) {
		return auth.Principal{}, auth.ErrUnauthenticated
	}
	if err != nil {
		return auth.Principal{}, err
	}
	return p, nil
}
