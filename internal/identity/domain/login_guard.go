package domain

import (
	"slices"
	"time"
)

// NFR-12: five failures within 15 minutes lock the phone number for 15 minutes.
const (
	maxLoginFailures = 5
	loginWindow      = 15 * time.Minute
	loginLockout     = 15 * time.Minute
)

// LoginGuardState is the stored form of a LoginGuard.
type LoginGuardState struct {
	FailedAt    []time.Time
	LockedUntil *time.Time
}

// LoginGuard limits password guessing for one phone number, whether or not it
// has an account. It keeps the time of each failure rather than a counter per
// fixed window, which would allow up to eight tries around a window boundary.
type LoginGuard struct{ s LoginGuardState }

// RestoreLoginGuard rebuilds a stored guard; the zero state is a fresh one.
func RestoreLoginGuard(s LoginGuardState) LoginGuard {
	s.FailedAt = slices.Clone(s.FailedAt)
	return LoginGuard{s}
}

// State returns the stored form.
func (g *LoginGuard) State() LoginGuardState {
	return LoginGuardState{FailedAt: slices.Clone(g.s.FailedAt), LockedUntil: g.s.LockedUntil}
}

// Check returns ErrLoginLocked while the number is locked. It must be called
// again under the row lock before accepting a correct password, because
// parallel guesses may have locked the number meanwhile.
func (g *LoginGuard) Check(now time.Time) error {
	if g.s.LockedUntil != nil && now.Before(*g.s.LockedUntil) {
		return ErrLoginLocked
	}
	return nil
}

// Fail records a wrong password. Failures during a lockout are ignored, so an
// attacker cannot extend it forever.
func (g *LoginGuard) Fail(now time.Time) {
	if g.Check(now) != nil {
		return
	}
	g.s.LockedUntil = nil
	g.s.FailedAt = slices.DeleteFunc(g.s.FailedAt, func(t time.Time) bool { return now.Sub(t) >= loginWindow })
	g.s.FailedAt = append(g.s.FailedAt, now)
	if len(g.s.FailedAt) >= maxLoginFailures {
		until := now.Add(loginLockout)
		g.s.FailedAt, g.s.LockedUntil = nil, &until
	}
}

// Reset forgets every failure: after a correct login, or a password reset.
func (g *LoginGuard) Reset() { g.s = LoginGuardState{} }
