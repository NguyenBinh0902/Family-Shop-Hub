package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/config"
)

// fakeSender remembers the codes it was asked to deliver.
type fakeSender struct {
	mu     sync.Mutex
	codes  map[kernel.Phone][]string
	err    error
	onSend func(context.Context)
}

func (f *fakeSender) Send(ctx context.Context, phone kernel.Phone, code string) error {
	if f.onSend != nil {
		f.onSend(ctx)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.codes[phone] = append(f.codes[phone], code)
	return f.err
}

func (e *env) requestReset(phone string) response {
	e.t.Helper()
	return e.do("POST", "/auth/password-reset/request", "", map[string]string{"phone": phone})
}

func (e *env) confirmReset(phone, code, newPassword string) response {
	e.t.Helper()
	return e.do("POST", "/auth/password-reset/confirm", "",
		map[string]string{"phone": phone, "code": code, "newPassword": newPassword})
}

// code requests a reset and returns the code delivered for it.
func (e *env) code(number string) string {
	e.t.Helper()
	e.requestReset(number).want(http.StatusAccepted, "")
	e.api.identity.Wait()
	e.sender.mu.Lock()
	defer e.sender.mu.Unlock()
	codes := e.sender.codes[kernel.Phone(number)]
	if len(codes) == 0 {
		e.t.Fatal("no code was delivered")
	}
	return codes[len(codes)-1]
}

// wrong returns a well-formed code that differs from code.
func wrong(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

const newPassword = "mật khẩu mới"

func TestPasswordReset_UC02(t *testing.T) {
	e := newEnv(t)
	first := e.register(phone)
	second := e.login(phone, password).cookie().Value
	other := e.register("0902222222")

	code := e.code(phone)
	if h := e.scalar("SELECT code_hash FROM password_reset_otps"); !strings.HasPrefix(h, "$argon2id$") {
		t.Errorf("code stored as %q", h)
	}
	r := e.confirmReset("+84 901 234 567", code, newPassword)
	r.want(http.StatusOK, "")
	c := r.cookie()
	if !c.HttpOnly || !c.Secure || c.MaxAge != 30*24*3600 {
		t.Errorf("cookie = %+v", c)
	}

	e.do("GET", "/me", c.Value, nil).want(http.StatusOK, "")
	e.do("GET", "/me", first, nil).want(http.StatusUnauthorized, "UNAUTHENTICATED")
	e.do("GET", "/me", second, nil).want(http.StatusUnauthorized, "UNAUTHENTICATED")
	e.do("GET", "/me", other, nil).want(http.StatusOK, "")
	e.login(phone, password).want(http.StatusUnauthorized, "INVALID_CREDENTIALS")
	e.login(phone, newPassword).want(http.StatusOK, "")
	e.login("0902222222", password).want(http.StatusOK, "")
	e.confirmReset(phone, code, "another password").want(http.StatusUnprocessableEntity, "OTP_INVALID")
	e.login(phone, newPassword).want(http.StatusOK, "")
}

func TestPasswordReset_UC02_FiveWrongCodes(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	code := e.code(phone)
	for range 4 {
		e.confirmReset(phone, wrong(code), newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
	}
	if n := e.scalar("SELECT attempts FROM password_reset_otps"); n != "4" {
		t.Fatalf("%s attempts recorded, want 4: failures were rolled back", n)
	}
	e.confirmReset(phone, wrong(code), newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
	e.confirmReset(phone, code, newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
	e.login(phone, password).want(http.StatusOK, "")

	// A new code starts over.
	e.clock.advance(time.Second)
	e.confirmReset(phone, e.code(phone), newPassword).want(http.StatusOK, "")
}

func TestPasswordReset_UC02_ParallelGuesses(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	code := e.code(phone)
	for _, r := range parallel(20, func(int) response { return e.confirmReset(phone, wrong(code), newPassword) }) {
		if r.Code != http.StatusUnprocessableEntity {
			t.Errorf("status %d: %s", r.Code, r.Body)
		}
	}
	if n := e.scalar("SELECT attempts FROM password_reset_otps"); n != "5" {
		t.Errorf("%s attempts, want 5", n)
	}
	e.confirmReset(phone, code, newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
}

func TestPasswordReset_UC02_ParallelUseOfOneCode(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	code := e.code(phone)
	ok := 0
	for _, r := range parallel(8, func(int) response { return e.confirmReset(phone, code, newPassword) }) {
		if r.Code == http.StatusOK {
			ok++
		}
	}
	if ok != 1 {
		t.Errorf("one code was accepted %d times", ok)
	}
}

func TestPasswordReset_UC02_Expiry(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	code := e.code(phone)
	e.clock.advance(5 * time.Minute)
	e.confirmReset(phone, code, newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
	e.clock.advance(-time.Second)
	e.confirmReset(phone, code, newPassword).want(http.StatusOK, "")
}

func TestPasswordReset_UC02_OnlyTheNewestCodeCounts(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	old := e.code(phone)
	e.clock.advance(time.Second)
	latest := e.code(phone)
	if old != latest { // one in a million
		e.confirmReset(phone, old, newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
	}
	e.confirmReset(phone, latest, newPassword).want(http.StatusOK, "")
}

func TestPasswordReset_UC02_CodeBelongsToOnePhone(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	e.register("0902222222")
	code := e.code(phone)
	e.confirmReset("0902222222", code, newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
	e.login("0902222222", password).want(http.StatusOK, "")
}

func TestPasswordReset_UC02_RequestLimit(t *testing.T) {
	for name, number := range map[string]string{"existing": phone, "unknown": "0909999999"} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.register(phone)
			e.register("0902222222")
			for range 3 {
				e.requestReset(number).want(http.StatusAccepted, "")
			}
			e.requestReset(number).want(http.StatusTooManyRequests, "OTP_LIMIT")
			e.requestReset("0902222222").want(http.StatusAccepted, "")
			e.clock.advance(time.Hour - time.Second)
			e.requestReset(number).want(http.StatusTooManyRequests, "OTP_LIMIT")
			e.clock.advance(time.Second)
			e.requestReset(number).want(http.StatusAccepted, "")
		})
	}
}

func TestPasswordReset_UC02_ParallelRequests(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	accepted := 0
	for _, r := range parallel(12, func(int) response { return e.requestReset(phone) }) {
		if r.Code == http.StatusAccepted {
			accepted++
		}
	}
	e.api.identity.Wait()
	if n := len(e.sender.codes[phone]); accepted != 3 || n != 3 {
		t.Errorf("accepted %d, delivered %d; want 3 and 3", accepted, n)
	}
}

func TestPasswordReset_UC02_DoesNotRevealAccounts(t *testing.T) {
	e, spy := newSpyEnv(t)
	e.register(phone)
	e.register("0902222222")
	e.exec("UPDATE users SET status = 'DISABLED' WHERE phone = '0902222222'")
	hashes := 0
	spy.onHash = func() { hashes++ }

	for _, number := range []string{phone, "0902222222", "0909999999"} {
		hashes, spy.verified = 0, 0
		r := e.requestReset(number)
		r.want(http.StatusAccepted, "")
		if r.Body.Len() != 0 || len(r.Result().Cookies()) != 0 || hashes != 1 {
			t.Errorf("%s: body %q, cookies %v, %d hashes", number, r.Body, r.Result().Cookies(), hashes)
		}
		e.api.identity.Wait()
		c := e.confirmReset(number, wrong(strings.Join(e.sender.codes[kernel.Phone(number)], "")), newPassword)
		c.want(http.StatusUnprocessableEntity, "OTP_INVALID")
		if spy.verified != 1 {
			t.Errorf("%s: %d verifications", number, spy.verified)
		}
	}
	if len(e.sender.codes) != 1 || len(e.sender.codes[phone]) != 1 {
		t.Errorf("codes were delivered to %v, want only %s", e.sender.codes, phone)
	}
}

// TestPasswordReset_RightCodeForNoAccount: a stored code that nobody received
// could still be guessed, and must not be worth anything.
func TestPasswordReset_RightCodeForNoAccount(t *testing.T) {
	for name, sql := range map[string]string{
		"disabled": "UPDATE users SET status = 'DISABLED'",
		"unknown":  "UPDATE users SET phone = '0908888888'",
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.register(phone)
			code := e.code(phone)
			e.exec(sql)
			e.confirmReset(phone, code, newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
			if n := e.scalar("SELECT count(*) FROM sessions"); n != "1" {
				t.Errorf("%s sessions", n)
			}
		})
	}
}

func TestPasswordReset_Validation(t *testing.T) {
	e, spy := newSpyEnv(t)
	e.register(phone)
	code := e.code(phone)
	e.requestReset("abc").want(http.StatusUnprocessableEntity, "VALIDATION")
	spy.verified = 0
	e.confirmReset(phone, code, "short").want(http.StatusUnprocessableEntity, "VALIDATION")
	e.confirmReset(phone, code, strings.Repeat("x", 129)).want(http.StatusUnprocessableEntity, "VALIDATION")
	for _, bad := range []string{"", "12345", "1234567", "abcdef"} {
		e.confirmReset(phone, bad, newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
	}
	e.confirmReset("abc", code, newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
	e.confirmReset("0907777777", code, newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
	if spy.verified != 0 {
		t.Errorf("%d verifications for input that cannot be right", spy.verified)
	}
	// None of that used up the code.
	e.confirmReset(phone, code, newPassword).want(http.StatusOK, "")
}

func TestPasswordReset_LiftsLoginLockout(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	code := e.code(phone)
	for range 5 {
		e.login(phone, "wrong password")
	}
	e.login(phone, password).want(http.StatusTooManyRequests, "NFR-12")
	e.confirmReset(phone, code, newPassword).want(http.StatusOK, "")
	e.login(phone, newPassword).want(http.StatusOK, "")
}

// TestPasswordReset_DuringLogin: a login that verified the old password must
// not end up with a session that outlives the reset.
func TestPasswordReset_DuringLogin(t *testing.T) {
	e, spy := newSpyEnv(t)
	e.register(phone)
	code := e.code(phone)
	spy.onVerify = func() {
		spy.onVerify = nil // only for the login's own verification
		e.confirmReset(phone, code, newPassword).want(http.StatusOK, "")
	}
	e.login(phone, password).want(http.StatusUnauthorized, "INVALID_CREDENTIALS")
	if n := e.scalar("SELECT count(*) FROM sessions WHERE revoked_at IS NULL"); n != "1" {
		t.Errorf("%s live sessions, want only the one from the reset", n)
	}
}

func TestPasswordReset_ReplacedWhileVerifying(t *testing.T) {
	e, spy := newSpyEnv(t)
	e.register(phone)
	old := e.code(phone)
	e.clock.advance(time.Second)
	spy.onVerify = func() { spy.onVerify = nil; e.code(phone) }
	e.confirmReset(phone, old, newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
	if n := e.scalar("SELECT sum(attempts) FROM password_reset_otps"); n != "0" {
		t.Errorf("%s attempts charged to the new code", n)
	}
}

func TestPasswordReset_HoldsNoConnection(t *testing.T) {
	e, spy := newSpyEnv(t)
	check := func() {
		if n := e.d.App.Stat().AcquiredConns(); n != 0 {
			t.Errorf("%d connections held while hashing", n)
		}
	}
	e.register(phone)
	spy.onHash, spy.onVerify = check, check
	e.confirmReset(phone, e.code(phone), newPassword).want(http.StatusOK, "")
}

// TestPasswordReset_DeliveryIsInvisible: neither a slow nor a failing provider
// may be noticed by the client, and leaving early must not stop the delivery.
func TestPasswordReset_DeliveryIsInvisible(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	e.sender.err = errors.New("provider is down")
	release := make(chan struct{})
	var ctxErr error
	var deadline bool
	e.sender.onSend = func(ctx context.Context) {
		<-release
		ctxErr = ctx.Err()
		_, deadline = ctx.Deadline()
	}

	answered := make(chan response, 1)
	go func() {
		ctx, cancel := context.WithCancel(context.Background())
		answered <- e.doCtx(ctx, "POST", "/auth/password-reset/request", "", map[string]string{"phone": phone})
		cancel() // as net/http does when the handler returns
		close(release)
	}()
	select {
	case r := <-answered:
		r.want(http.StatusAccepted, "")
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the response waited for the delivery")
	}
	e.api.identity.Wait()
	if ctxErr != nil || !deadline {
		t.Errorf("delivery context: err %v, has deadline %v", ctxErr, deadline)
	}
	if !strings.Contains(e.logs.String(), "provider is down") {
		t.Error("the failure was not logged")
	}
}

func TestPasswordReset_Disabled(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	e.do("GET", "/auth/config", "", nil).want(http.StatusOK, "")
	if b := e.do("GET", "/auth/config", "", nil).Body.String(); !strings.Contains(b, `"passwordResetEnabled":true`) {
		t.Errorf("config = %s", b)
	}
	code := e.code(phone)

	e.build(slog.New(slog.DiscardHandler), testHasher(), nil)
	if b := e.do("GET", "/auth/config", "", nil).Body.String(); !strings.Contains(b, `"passwordResetEnabled":false`) {
		t.Errorf("config = %s", b)
	}
	for _, number := range []string{phone, "0909999999", "abc"} {
		e.requestReset(number).want(http.StatusServiceUnavailable, "PASSWORD_RESET_UNAVAILABLE")
		e.confirmReset(number, code, newPassword).want(http.StatusServiceUnavailable, "PASSWORD_RESET_UNAVAILABLE")
	}
	e.login(phone, password).want(http.StatusOK, "")
}

func TestNewOTPSender_UC02_NoCodesInProductionLog(t *testing.T) {
	if s := newOTPSender(config.API{Env: "production"}, slog.New(slog.DiscardHandler)); s != nil {
		t.Errorf("production sends codes with %T", s)
	}

	var logs bytes.Buffer
	s := newOTPSender(config.API{Env: "development"}, slog.New(slog.NewTextHandler(&logs, nil)))
	if err := s.Send(context.Background(), phone, "012345"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "012345") || strings.Contains(logs.String(), phone) {
		t.Errorf("development log = %s", logs.String())
	}
}

func TestPasswordReset_NFR13_Logs(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	e.sender.err = errors.New("provider is down")
	code := e.code(phone)
	e.confirmReset(phone, wrong(code), newPassword)
	e.confirmReset(phone, code, newPassword).want(http.StatusOK, "")
	e.api.identity.Wait()
	// Timestamps and IDs may contain any six digits, so look for the value.
	for _, secret := range []string{`"` + code + `"`, newPassword, phone, "argon2id"} {
		if strings.Contains(e.logs.String(), secret) {
			t.Errorf("log contains %q", secret)
		}
	}
}

// TestPasswordReset_HopelessRequestsAreCheap: hashing is the expensive part,
// so it must not be reachable without limit by anonymous clients.
func TestPasswordReset_HopelessRequestsAreCheap(t *testing.T) {
	e, spy := newSpyEnv(t)
	e.register(phone)
	code := ""
	for range 3 {
		e.clock.advance(time.Second)
		code = e.code(phone)
	}
	hashes := 0
	spy.onHash = func() { hashes++ }
	e.requestReset(phone).want(http.StatusTooManyRequests, "OTP_LIMIT")
	if hashes != 0 {
		t.Error("a request over the limit still costs a hash")
	}
	e.confirmReset(phone, code, newPassword).want(http.StatusOK, "")
	spy.verified = 0
	e.confirmReset(phone, code, newPassword).want(http.StatusUnprocessableEntity, "OTP_INVALID")
	if spy.verified != 0 {
		t.Error("a used code still costs a verification")
	}
}

// TestPasswordReset_SerializedWithLogin holds the row lock that Login takes
// and checks that both steps of a reset wait for it.
func TestPasswordReset_SerializedWithLogin(t *testing.T) {
	for name, act := range map[string]func(*env, string) response{
		"request": func(e *env, _ string) response { return e.requestReset(phone) },
		"confirm": func(e *env, code string) response { return e.confirmReset(phone, code, newPassword) },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.register(phone)
			code := e.code(phone)
			ctx := context.Background()
			tx, err := e.d.Owner.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, "SELECT 1 FROM login_attempts WHERE phone = $1 FOR UPDATE", phone); err != nil {
				t.Fatal(err)
			}

			done := make(chan response, 1)
			go func() { done <- act(e, code) }()
			select {
			case r := <-done:
				t.Fatalf("did not wait for the lock: %d %s", r.Code, r.Body)
			case <-time.After(300 * time.Millisecond):
			}
			// The login now creates its session and commits. Waiting late in
			// the reset is not enough: had it revoked the sessions before
			// waiting, this one would outlive the reset.
			if _, err := tx.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at)
				SELECT sha256('login'), id, now(), now(), now() + interval '1 day' FROM users`); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if r := <-done; r.Code >= 300 {
				t.Errorf("after the lock was released: %d %s", r.Code, r.Body)
			}
			if name == "confirm" && e.scalar("SELECT revoked_at IS NULL FROM sessions WHERE token_hash = sha256('login')") == "true" {
				t.Error("the racing login's session survived the password reset")
			}
		})
	}
}
