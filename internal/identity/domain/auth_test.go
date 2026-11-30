package domain

import (
	"errors"
	"testing"
	"time"

	"familyshop-hub/internal/kernel"
)

var t0 = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

func TestUser(t *testing.T) {
	id := kernel.NewID()
	u := NewUser(id, Registration{Phone: "0901234567", DisplayName: "A"}, "hash", t0)
	if want := (UserState{id, "0901234567", "A", "hash", UserStatusActive, t0}); u.State() != want {
		t.Errorf("state = %+v", u.State())
	}
	for status, want := range map[UserStatus]bool{UserStatusActive: true, UserStatusDisabled: false, UserStatusUnknown: false} {
		if got := RestoreUser(UserState{Status: status}).CanLogin(); got != want {
			t.Errorf("CanLogin with status %d = %v", status, got)
		}
	}
}

func TestSession_UC02_SlidingExpiry(t *testing.T) {
	const day = 24 * time.Hour
	s := NewSession(TokenHash{1}, kernel.NewID(), t0)
	if s.Expired(t0.Add(30*day - 1)) {
		t.Error("expired before 30 days")
	}
	if !s.Expired(t0.Add(30 * day)) {
		t.Error("still valid after 30 days unused")
	}

	if same, changed := s.Touch(t0.Add(5*time.Minute - 1)); changed || same != s {
		t.Error("a use within 5 minutes should not be written")
	}
	later := t0.Add(5 * time.Minute)
	touched, changed := s.Touch(later)
	if !changed || touched.LastSeenAt != later || touched.ExpiresAt != later.Add(30*day) {
		t.Errorf("touched = %+v, %v", touched, changed)
	}
	if touched.TokenHash != s.TokenHash || touched.UserID != s.UserID || touched.CreatedAt != t0 {
		t.Error("Touch changed the identity of the session")
	}
}

func failAt(g *LoginGuard, offsets ...time.Duration) {
	for _, d := range offsets {
		g.Fail(t0.Add(d))
	}
}

func TestLoginGuard_NFR12(t *testing.T) {
	const m = time.Minute
	tests := []struct {
		name   string
		fails  []time.Duration
		at     time.Duration
		locked bool
	}{
		{"fresh", nil, 0, false},
		{"four failures", []time.Duration{0, 1, 2, 3}, 4, false},
		{"five failures", []time.Duration{0, 1, 2, 3, 4}, 4, true},
		{"fifth just inside the window", []time.Duration{0, m, m, m, 15*m - 1}, 15 * m, true},
		{"first failure exactly 15 minutes old no longer counts", []time.Duration{0, m, m, m, 15 * m}, 15 * m, false},
		{"four around a window boundary, then more", []time.Duration{14 * m, 14 * m, 14 * m, 14 * m, 16 * m}, 16 * m, true},
		{"locked until just before 15 minutes", []time.Duration{0, 0, 0, 0, 2 * m}, 17*m - 1, true},
		{"unlocked 15 minutes after the fifth failure", []time.Duration{0, 0, 0, 0, 2 * m}, 17 * m, false},
		{"failures while locked do not extend it", []time.Duration{0, 0, 0, 0, 0, 10 * m, 14 * m}, 15 * m, false},
		{"after a lockout counting starts over", []time.Duration{0, 0, 0, 0, 0, 15 * m, 15 * m, 15 * m, 15 * m}, 15 * m, false},
		{"a second lockout needs five new failures", []time.Duration{0, 0, 0, 0, 0, 15 * m, 15 * m, 15 * m, 15 * m, 15 * m}, 16 * m, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var g LoginGuard
			failAt(&g, tt.fails...)
			err := g.Check(t0.Add(tt.at))
			if errors.Is(err, ErrLoginLocked) != tt.locked || (err != nil) != tt.locked {
				t.Errorf("Check = %v, want locked=%v", err, tt.locked)
			}
		})
	}
}

func TestLoginGuard_Reset(t *testing.T) {
	var g LoginGuard
	failAt(&g, 0, 0, 0, 0)
	g.Reset()
	failAt(&g, 1)
	if g.Check(t0.Add(1)) != nil {
		t.Error("failures before a correct login still count")
	}
	failAt(&g, 1, 1, 1, 1)
	if g.Check(t0.Add(1)) == nil {
		t.Fatal("not locked")
	}
	g.Reset()
	if g.Check(t0.Add(1)) != nil {
		t.Error("a password reset does not unlock")
	}
}

func TestLoginGuard_StateRoundTrip(t *testing.T) {
	// Storing and loading between failures must not change the outcome.
	var g LoginGuard
	for range 5 {
		g.Fail(t0)
		g = RestoreLoginGuard(g.State())
	}
	if g.Check(t0) == nil {
		t.Error("not locked after a round trip")
	}
	if n := len(g.State().FailedAt); n != 0 {
		t.Errorf("%d failures kept after locking", n)
	}

	g.Fail(t0.Add(time.Hour))
	if s := g.State(); s.LockedUntil != nil || len(s.FailedAt) != 1 {
		t.Errorf("a failure after the lockout left %+v, want no lock and one failure", s)
	}

	stored := LoginGuardState{FailedAt: []time.Time{t0.Add(-time.Hour), t0}}
	g = RestoreLoginGuard(stored)
	g.Fail(t0.Add(1))
	if !stored.FailedAt[0].Equal(t0.Add(-time.Hour)) {
		t.Error("the guard modified the caller's slice")
	}
	state := g.State()
	state.FailedAt[0] = time.Time{}
	if g.State().FailedAt[0].IsZero() {
		t.Error("State exposes the guard's own slice")
	}
}

func TestCheckOTPRequest_UC02(t *testing.T) {
	for recent, limited := range map[int]bool{0: false, 2: false, 3: true, 4: true} {
		if err := CheckOTPRequest(recent); (err != nil) != limited || (limited && !errors.Is(err, ErrTooManyOTPRequests)) {
			t.Errorf("after %d requests: %v", recent, err)
		}
	}
	if OTPRequestWindow != time.Hour {
		t.Error("UC-02 says three requests per hour")
	}
}

func TestOTP_UC02(t *testing.T) {
	newOTP := func() OTP { return NewOTP(kernel.NewID(), "0901234567", "hash", t0) }
	end := t0.Add(5 * time.Minute)

	t.Run("right code works once", func(t *testing.T) {
		o := newOTP()
		if err := o.Attempt(true, t0); err != nil {
			t.Fatal(err)
		}
		if s := o.State(); s.UsedAt == nil || !s.UsedAt.Equal(t0) {
			t.Errorf("state = %+v", s)
		}
		if err := o.Attempt(true, t0); !errors.Is(err, ErrOTPInvalid) {
			t.Errorf("second use: %v", err)
		}
	})
	t.Run("expiry", func(t *testing.T) {
		o := newOTP()
		if err := o.Attempt(true, end); !errors.Is(err, ErrOTPInvalid) {
			t.Errorf("at 5 minutes: %v", err)
		}
		if o.State().UsedAt != nil {
			t.Error("a refused code was marked used")
		}
		if err := o.Attempt(true, end.Add(-1)); err != nil {
			t.Errorf("just before 5 minutes: %v", err)
		}
	})
	t.Run("fifth wrong try disables it", func(t *testing.T) {
		o := newOTP()
		for i := range 5 {
			if !o.Usable(t0) {
				t.Fatalf("unusable after %d wrong tries", i)
			}
			if err := o.Attempt(false, t0); !errors.Is(err, ErrOTPInvalid) {
				t.Fatal(err)
			}
			o = RestoreOTP(o.State())
		}
		if err := o.Attempt(true, t0); !errors.Is(err, ErrOTPInvalid) {
			t.Errorf("right code after five wrong ones: %v", err)
		}
		_ = o.Attempt(false, t0)
		if n := o.State().Attempts; n != 5 {
			t.Errorf("attempts = %d; the database allows at most 5", n)
		}
	})
	t.Run("right code on the fifth try", func(t *testing.T) {
		o := newOTP()
		for range 4 {
			_ = o.Attempt(false, t0)
		}
		if err := o.Attempt(true, t0); err != nil {
			t.Error(err)
		}
	})
}
