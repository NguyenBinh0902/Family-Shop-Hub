package main

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"familyshop-hub/internal/identity/adapter/argon2"
	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/platform/auth"
	"familyshop-hub/internal/platform/httpserver"
)

// spyHasher runs a hook in the middle of a login, while the password is being
// verified and no transaction is open.
type spyHasher struct {
	*argon2.Hasher
	verified int
	onVerify func()
	onHash   func()
}

func (s *spyHasher) Hash(ctx context.Context, p string) (string, error) {
	if s.onHash != nil {
		s.onHash()
	}
	return s.Hasher.Hash(ctx, p)
}

func (s *spyHasher) Verify(ctx context.Context, hash, p string) (bool, error) {
	s.verified++
	if s.onVerify != nil {
		s.onVerify()
	}
	return s.Hasher.Verify(ctx, hash, p)
}

func newSpyEnv(t *testing.T) (*env, *spyHasher) {
	t.Helper()
	e := newEnv(t)
	spy := &spyHasher{Hasher: testHasher()}
	logger := slog.New(slog.DiscardHandler)
	a, err := newAPI(context.Background(), e.d.App, logger, deps{
		clock: e.clock, hasher: spy, cookies: auth.Cookies{Secure: true, TTL: domain.SessionTTL},
	})
	if err != nil {
		t.Fatal(err)
	}
	e.engine = httpserver.NewEngine(logger, a.routes)
	return e, spy
}

func TestLogin_ChangesDuringVerification(t *testing.T) {
	tests := map[string]struct {
		sql  string
		want int
		code string
	}{
		"nothing":          {"SELECT 1", http.StatusOK, ""},
		"password changed": {"UPDATE users SET password_hash = 'changed'", http.StatusUnauthorized, "INVALID_CREDENTIALS"},
		"user disabled":    {"UPDATE users SET status = 'DISABLED'", http.StatusUnauthorized, "INVALID_CREDENTIALS"},
		"phone locked":     {"UPDATE login_attempts SET locked_until = now() + interval '10 years'", http.StatusTooManyRequests, "NFR-12"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			e, spy := newSpyEnv(t)
			e.register(phone)
			spy.onVerify = func() { e.exec(tt.sql) }
			e.login(phone, password).want(tt.want, tt.code)
			want := "1" // from registering
			if tt.want == http.StatusOK {
				want = "2"
			}
			if got := e.scalar("SELECT count(*) FROM sessions"); got != want {
				t.Errorf("%s sessions, want %s", got, want)
			}
		})
	}
}

func TestLogin_WorkDoesNotRevealAccounts(t *testing.T) {
	e, spy := newSpyEnv(t)
	e.register(phone)
	for number, want := range map[string]int{phone: 1, "0909999999": 1} {
		spy.verified = 0
		e.login(number, "wrong password")
		if spy.verified != want {
			t.Errorf("%s: %d verifications, want %d", number, spy.verified, want)
		}
	}
	// Input that cannot be right costs nothing.
	spy.verified = 0
	e.login(phone, strings.Repeat("x", 129))
	e.login("abc", password)
	if spy.verified != 0 {
		t.Errorf("%d verifications for impossible input", spy.verified)
	}
	// Nor does a locked number, which would otherwise be a way to load the CPU.
	for range 5 {
		e.login(phone, "wrong password")
	}
	spy.verified = 0
	e.login(phone, password).want(http.StatusTooManyRequests, "NFR-12")
	if spy.verified != 0 {
		t.Error("a locked number still costs a verification")
	}
}

func TestPasswordHashing_HoldsNoConnection(t *testing.T) {
	e, spy := newSpyEnv(t)
	check := func() {
		if n := e.d.App.Stat().AcquiredConns(); n != 0 {
			t.Errorf("%d connections held while hashing", n)
		}
	}
	spy.onHash, spy.onVerify = check, check
	e.register(phone)
	e.login(phone, password).want(http.StatusOK, "")
}
