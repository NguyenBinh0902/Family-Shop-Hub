package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
)

// sendTimeout bounds the delivery of one code.
const sendTimeout = 30 * time.Second

// PasswordResetEnabled reports whether codes can be sent.
func (s *Service) PasswordResetEnabled() bool { return s.sender != nil }

// RequestPasswordReset sends a one-time code (UC-02).
//
// The outcome must not reveal whether the number has an account, so unknown
// numbers take the same path: they count towards the limit, cost a hash and
// get a stored code that nobody receives. The code is sent in the background
// because waiting for an SMS provider, or reporting its failure, would give
// existing accounts away.
func (s *Service) RequestPasswordReset(ctx context.Context, phone string) error {
	if !s.PasswordResetEnabled() {
		return domain.ErrPasswordResetUnavailable
	}
	number, err := kernel.ParsePhone(phone)
	if err != nil {
		return kernel.NewValidationError(kernel.FieldError{Field: "phone", Message: "Số điện thoại không đúng định dạng"})
	}

	// Checked before the costly hash, and again below under the same lock
	// that guards the insert.
	err = s.tx.InSystemTx(ctx, func(ctx context.Context, r Repos) error {
		return s.checkOTPLimit(ctx, r, number)
	})
	if err != nil {
		return err
	}
	code, err := domain.NewOTPCode(s.random)
	if err != nil {
		return err
	}
	hash, err := s.hasher.Hash(ctx, code)
	if err != nil {
		return err
	}

	deliver := false
	err = s.tx.InSystemTx(ctx, func(ctx context.Context, r Repos) error {
		if err := s.checkOTPLimit(ctx, r, number); err != nil {
			return err
		}
		user, found, err := findUser(ctx, r, number)
		if err != nil {
			return err
		}
		deliver = found && user.CanLogin()
		return r.OTPs.Create(ctx, domain.NewOTP(kernel.NewID(), number, hash, s.clock.Now()))
	})
	if err != nil {
		return err
	}
	if deliver {
		s.send(ctx, number, code)
	}
	return nil
}

// checkOTPLimit locks the phone number, then applies the request limit.
func (s *Service) checkOTPLimit(ctx context.Context, r Repos, phone kernel.Phone) error {
	if _, err := r.LoginAttempts.Lock(ctx, phone); err != nil {
		return err
	}
	recent, err := r.OTPs.CountSince(ctx, phone, s.clock.Now().Add(-domain.OTPRequestWindow))
	if err != nil {
		return err
	}
	return domain.CheckOTPRequest(recent)
}

func (s *Service) send(ctx context.Context, phone kernel.Phone, code string) {
	// The request's context ends with the response; the delivery must not.
	ctx = context.WithoutCancel(ctx)
	s.background.Go(func() {
		ctx, cancel := context.WithTimeout(ctx, sendTimeout)
		defer cancel()
		if err := s.sender.Send(ctx, phone, code); err != nil {
			s.logger.ErrorContext(ctx, "send password reset code",
				slog.String("phone", phone.Masked()), slog.Any("error", err))
		}
	})
}

// ResetPasswordCommand is the input of ResetPassword.
type ResetPasswordCommand struct {
	Phone, Code, NewPassword string
}

// ResetPassword sets a new password with a one-time code, ends every session
// of the user and starts a new one (UC-02). It also lifts a login lockout.
//
// Like Login, it hashes between two transactions and decides in the second,
// under the same row lock. A login racing with it therefore either finishes
// first, and its session is revoked here, or sees the new password and fails.
func (s *Service) ResetPassword(ctx context.Context, cmd ResetPasswordCommand) (LoggedIn, error) {
	if !s.PasswordResetEnabled() {
		return LoggedIn{}, domain.ErrPasswordResetUnavailable
	}
	if err := domain.CheckNewPassword(cmd.NewPassword); err != nil {
		return LoggedIn{}, err
	}
	number, err := kernel.ParsePhone(cmd.Phone)
	if err != nil || !domain.IsOTPCode(cmd.Code) {
		return LoggedIn{}, domain.ErrOTPInvalid
	}

	var tried domain.OTPState
	err = s.tx.InSystemTx(ctx, func(ctx context.Context, r Repos) error {
		otp, err := lockLatestOTP(ctx, r, number)
		if err != nil {
			return err
		}
		if !otp.Usable(s.clock.Now()) {
			return domain.ErrOTPInvalid
		}
		tried = otp.State()
		return nil
	})
	if err != nil {
		return LoggedIn{}, err
	}

	matches, err := s.hasher.Verify(ctx, tried.CodeHash, cmd.Code)
	if err != nil {
		return LoggedIn{}, err
	}
	var newHash string
	if matches {
		if newHash, err = s.hasher.Hash(ctx, cmd.NewPassword); err != nil {
			return LoggedIn{}, err
		}
	}
	token, tokenHash, err := domain.NewToken(s.random)
	if err != nil {
		return LoggedIn{}, err
	}

	var (
		user    domain.User
		outcome error
	)
	err = s.tx.InSystemTx(ctx, func(ctx context.Context, r Repos) error {
		now := s.clock.Now()
		otp, err := lockLatestOTP(ctx, r, number)
		if err != nil {
			return err
		}
		if otp.State().ID != tried.ID {
			return domain.ErrOTPInvalid // replaced by a newer code meanwhile
		}
		// As in Login, a failed attempt is committed, not rolled back.
		outcome = otp.Attempt(matches, now)
		if err := r.OTPs.Save(ctx, otp); err != nil {
			return err
		}
		if outcome != nil {
			return nil
		}

		var found bool
		if user, found, err = findUser(ctx, r, number); err != nil {
			return err
		}
		if !found || !user.CanLogin() {
			outcome = domain.ErrOTPInvalid
			return nil
		}
		id := user.State().ID
		if err := r.Users.SetPassword(ctx, id, newHash); err != nil {
			return err
		}
		if err := r.Sessions.RevokeAll(ctx, id, now); err != nil {
			return err
		}
		if err := r.LoginAttempts.Save(ctx, number, domain.LoginGuard{}); err != nil {
			return err
		}
		return r.Sessions.Create(ctx, domain.NewSession(tokenHash, id, now))
	})
	if err == nil {
		err = outcome
	}
	if err != nil {
		return LoggedIn{}, err
	}
	return LoggedIn{User: user.State(), Token: token}, nil
}

// lockLatestOTP locks the phone number, then returns its newest code.
func lockLatestOTP(ctx context.Context, r Repos, phone kernel.Phone) (domain.OTP, error) {
	if _, err := r.LoginAttempts.Lock(ctx, phone); err != nil {
		return domain.OTP{}, err
	}
	otp, err := r.OTPs.Latest(ctx, phone)
	if errors.Is(err, ErrNotFound) {
		return domain.OTP{}, domain.ErrOTPInvalid
	}
	return otp, err
}
