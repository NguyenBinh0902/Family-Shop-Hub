package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"familyshop-hub/internal/identity/app"
	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/auth"
	"familyshop-hub/internal/platform/db/dbtest"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/httpserver"
	"familyshop-hub/internal/platform/problem"
	"familyshop-hub/internal/platform/tenant"
)

// clock is a settable clock, safe for parallel requests.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type env struct {
	t      *testing.T
	d      *dbtest.DB
	engine *gin.Engine
	clock  *clock
	logs   *bytes.Buffer
	api    *api
	sender *fakeSender
	stores *fakeStores
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, d: dbtest.NewDB(t), logs: &bytes.Buffer{},
		clock: &clock{t: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)}}
	logger := slog.New(slog.NewJSONHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	e.sender = &fakeSender{codes: map[kernel.Phone][]string{}}
	e.stores = &fakeStores{}
	e.build(logger, testHasher(), e.sender)
	return e
}

// build assembles the API and waits for its background work when the test ends.
func (e *env) build(logger *slog.Logger, hasher app.PasswordHasher, sender app.OTPSender) {
	e.t.Helper()
	a, err := newAPI(context.Background(), e.d.App, logger, deps{
		clock: e.clock, hasher: hasher, sender: sender, stores: storesOrNil(e.stores), cookies: auth.Cookies{Secure: true, TTL: domain.SessionTTL},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	e.api, e.engine = a, httpserver.NewEngine(logger, a.routes)
	e.t.Cleanup(a.identity.Wait)
}

type response struct {
	*httptest.ResponseRecorder
	t *testing.T
}

func (e *env) do(method, path, token string, body any) response {
	e.t.Helper()
	return e.doCtx(context.Background(), method, path, token, body)
}

func (e *env) doCtx(ctx context.Context, method, path, token string, body any) response {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, "/api/v1"+path, &buf).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Cookie", "__Host-session="+token)
	}
	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	return response{rec, e.t}
}

func (r response) want(status int, code string) {
	r.t.Helper()
	var p problem.Problem
	// Only error bodies carry a rule code; a success body may have its own
	// "code" field, such as an invitation code.
	if r.Header().Get("Content-Type") == problem.ContentType {
		_ = json.Unmarshal(r.Body.Bytes(), &p)
	}
	if r.Code != status || p.Code != code {
		r.t.Fatalf("got %d %q, want %d %q; body %s", r.Code, p.Code, status, code, r.Body)
	}
}

func (r response) cookie() *http.Cookie {
	r.t.Helper()
	cookies := r.Result().Cookies()
	if len(cookies) != 1 {
		r.t.Fatalf("%d cookies set, want 1: %v", len(cookies), r.Header()["Set-Cookie"])
	}
	return cookies[0]
}

const (
	phone    = "0901234567"
	password = "mật khẩu 1"
)

func registration(phone string) map[string]string {
	return map[string]string{"phone": phone, "displayName": "Nguyễn Văn A", "password": password, "householdName": "Hộ A"}
}

// register creates an account and returns its session token.
func (e *env) register(phone string) string {
	e.t.Helper()
	r := e.do("POST", "/auth/register", "", registration(phone))
	r.want(http.StatusCreated, "")
	return r.cookie().Value
}

func (e *env) login(phone, password string) response {
	e.t.Helper()
	return e.do("POST", "/auth/login", "", map[string]string{"phone": phone, "password": password})
}

func (e *env) scalar(sql string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.d.Owner.QueryRow(context.Background(), "SELECT ("+sql+")::text", args...).Scan(&s); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return s
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Owner.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func TestRegister_UC01(t *testing.T) {
	e := newEnv(t)
	r := e.do("POST", "/auth/register", "", registration("+84 901 234 567"))
	r.want(http.StatusCreated, "")

	c := r.cookie()
	if c.Name != "__Host-session" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode ||
		c.Path != "/" || c.Domain != "" || c.MaxAge != 30*24*3600 {
		t.Errorf("NFR-06: cookie = %+v", c)
	}
	if got := e.scalar("SELECT phone FROM users"); got != phone {
		t.Errorf("stored phone %s", got)
	}
	if got := e.scalar("SELECT concat(count(*), ' ', min(role), ' ', count(store_id), ' ', min(status)) FROM memberships"); got != "1 OWNER 0 ACTIVE" {
		t.Errorf("membership: %s", got)
	}
	if got := e.scalar("SELECT concat(name, '|', plan_code, '|', max_stores, '|', max_members) FROM households"); got != "Hộ A|FREE|5|20" {
		t.Errorf("household: %s", got)
	}
	if got := e.scalar("SELECT concat(action, ' ', actor_id = (SELECT id FROM users)) FROM audit_logs"); got != "household.created t" {
		t.Errorf("BR-26: %s", got)
	}

	me := e.do("GET", "/me", c.Value, nil)
	me.want(http.StatusOK, "")
	var body httpapi.Me
	if err := json.Unmarshal(me.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.User.Phone != phone || body.User.DisplayName != "Nguyễn Văn A" || len(body.Households) != 1 {
		t.Fatalf("me = %+v", body)
	}
	if h := body.Households[0]; h.Name != "Hộ A" || h.Suspended || len(h.Memberships) != 1 ||
		h.Memberships[0].Role != httpapi.OWNER || h.Memberships[0].StoreId != nil {
		t.Errorf("household = %+v", h)
	}
	if len(me.Result().Cookies()) != 0 {
		t.Error("a fresh session was renewed")
	}
}

func TestRegister_UC01_Duplicate(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	e.do("POST", "/auth/register", "", registration("+84901234567")).want(http.StatusConflict, "PHONE_TAKEN")
	if n := e.scalar("SELECT concat((SELECT count(*) FROM households), (SELECT count(*) FROM sessions), (SELECT count(*) FROM audit_logs))"); n != "111" {
		t.Errorf("households, sessions, audit = %s, want 111", n)
	}
}

func TestRegister_UC01_ParallelSamePhone(t *testing.T) {
	e := newEnv(t)
	var created, taken int
	for _, r := range parallel(8, func(int) response { return e.do("POST", "/auth/register", "", registration(phone)) }) {
		switch r.Code {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			taken++
		}
	}
	if created != 1 || taken != 7 || e.scalar("SELECT count(*) FROM households") != "1" {
		t.Errorf("created=%d taken=%d households=%s", created, taken, e.scalar("SELECT count(*) FROM households"))
	}
}

func parallel(n int, fn func(i int) response) []response {
	out := make([]response, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { out[i] = fn(i) })
	}
	wg.Wait()
	return out
}

func TestRegister_UC01_FieldErrors(t *testing.T) {
	e := newEnv(t)
	r := e.do("POST", "/auth/register", "", map[string]string{"phone": "1", "displayName": "", "password": "x", "householdName": ""})
	r.want(http.StatusUnprocessableEntity, "VALIDATION")
	for _, f := range []string{"phone", "displayName", "password", "householdName"} {
		if !strings.Contains(r.Body.String(), `"field":"`+f+`"`) {
			t.Errorf("no error for %s: %s", f, r.Body)
		}
	}
}

func TestLogin_UC02(t *testing.T) {
	e := newEnv(t)
	first := e.register(phone)
	r := e.login("+84 901.234.567", password)
	r.want(http.StatusOK, "")
	second := r.cookie().Value
	e.do("GET", "/me", second, nil).want(http.StatusOK, "")

	out := e.do("POST", "/auth/logout", second, nil)
	out.want(http.StatusNoContent, "")
	if c := out.cookie(); c.Value != "" || c.MaxAge >= 0 || c.Name != "__Host-session" {
		t.Errorf("logout cookie = %+v", c)
	}
	e.do("GET", "/me", second, nil).want(http.StatusUnauthorized, "UNAUTHENTICATED")
	e.do("GET", "/me", first, nil).want(http.StatusOK, "") // other devices stay logged in
}

func TestLogin_UC02_FailuresAreIndistinguishable(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	e.register("0902222222")
	e.exec("UPDATE users SET status = 'DISABLED' WHERE phone = '0902222222'")

	strip := func(r response) string {
		var p problem.Problem
		if err := json.Unmarshal(r.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		p.RequestID = ""
		b, _ := json.Marshal(p)
		return string(b)
	}
	want := e.login(phone, "wrong password")
	want.want(http.StatusUnauthorized, "INVALID_CREDENTIALS")
	for name, r := range map[string]response{
		"unknown phone":                 e.login("0909999999", password),
		"disabled user, right password": e.login("0902222222", password),
		"malformed phone":               e.login("abc", password),
		"empty password":                e.login(phone, ""),
		"overlong password":             e.login(phone, strings.Repeat("x", 129)),
	} {
		if r.Code != want.Code || strip(r) != strip(want) || len(r.Result().Cookies()) != 0 {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
	}
}

func TestLogin_NFR12_Lockout(t *testing.T) {
	for name, number := range map[string]string{"existing": phone, "unknown": "0909999999"} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.register(phone)
			for range 5 {
				e.login(number, "wrong password").want(http.StatusUnauthorized, "INVALID_CREDENTIALS")
			}
			e.login(number, password).want(http.StatusTooManyRequests, "NFR-12")
			e.clock.advance(15*time.Minute - time.Second)
			e.login(number, password).want(http.StatusTooManyRequests, "NFR-12")
			e.clock.advance(time.Second)
			if number == phone {
				e.login(number, password).want(http.StatusOK, "")
			} else {
				e.login(number, password).want(http.StatusUnauthorized, "INVALID_CREDENTIALS")
			}
		})
	}
}

func TestLogin_NFR12_SuccessResetsAndPhonesAreIndependent(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	e.register("0902222222")
	for range 2 {
		for range 4 {
			e.login(phone, "wrong password").want(http.StatusUnauthorized, "INVALID_CREDENTIALS")
		}
		e.login(phone, password).want(http.StatusOK, "")
	}
	for range 5 {
		e.login(phone, "wrong password")
	}
	e.login("0902222222", password).want(http.StatusOK, "")
}

func TestLogin_NFR12_ParallelGuesses(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	wrong := 0
	for _, r := range parallel(20, func(int) response { return e.login(phone, "wrong password") }) {
		if r.Code == http.StatusUnauthorized {
			wrong++
		} else if r.Code != http.StatusTooManyRequests {
			t.Errorf("status %d: %s", r.Code, r.Body)
		}
	}
	if wrong != 5 {
		t.Errorf("%d guesses were evaluated, want exactly 5", wrong)
	}
	e.login(phone, password).want(http.StatusTooManyRequests, "NFR-12")
}

func TestSession_UC02_SlidingExpiry(t *testing.T) {
	const day = 24 * time.Hour
	e := newEnv(t)
	token := e.register(phone)

	e.clock.advance(29 * day)
	r := e.do("GET", "/me", token, nil)
	r.want(http.StatusOK, "")
	// The browser must extend its cookie too, or it would drop it 30 days
	// after login no matter how often the app is used.
	if c := r.cookie(); c.Value != token || c.MaxAge != 30*24*3600 || !c.HttpOnly {
		t.Errorf("renewed cookie = %+v", c)
	}
	e.clock.advance(29 * day)
	e.do("GET", "/me", token, nil).want(http.StatusOK, "")
	e.clock.advance(30 * day)
	e.do("GET", "/me", token, nil).want(http.StatusUnauthorized, "UNAUTHENTICATED")
}

func TestLogout_WinsOverRenewal(t *testing.T) {
	e := newEnv(t)
	token := e.register(phone)
	e.clock.advance(time.Hour) // this request also renews the session
	if c := e.do("POST", "/auth/logout", token, nil).cookie(); c.Value != "" || c.MaxAge >= 0 {
		t.Errorf("cookie = %+v, want it deleted", c)
	}
	e.do("GET", "/me", token, nil).want(http.StatusUnauthorized, "UNAUTHENTICATED")
}

func TestSession_NFR06(t *testing.T) {
	e := newEnv(t)
	token := e.register(phone)
	if got := e.scalar("SELECT token_hash = sha256($1::text::bytea) FROM sessions", token); got != "true" {
		t.Error("sessions does not hold the SHA-256 of the token")
	}
	if h := e.scalar("SELECT password_hash FROM users"); !strings.HasPrefix(h, "$argon2id$") {
		t.Errorf("password hash %q", h)
	}
	for _, bad := range []string{"", "x", token[:42] + "!", strings.Repeat("a", 43)} {
		e.do("GET", "/me", bad, nil).want(http.StatusUnauthorized, "UNAUTHENTICATED")
	}
	e.exec("UPDATE users SET status = 'DISABLED'")
	e.do("GET", "/me", token, nil).want(http.StatusUnauthorized, "UNAUTHENTICATED")
}

func TestLogs_NFR13(t *testing.T) {
	e := newEnv(t)
	token := e.register(phone)
	second := e.login(phone, password).cookie().Value
	e.login(phone, "sai mật khẩu bí mật")
	e.do("GET", "/me", token, nil)
	e.do("POST", "/auth/logout", token, nil)
	e.exec("ALTER TABLE users RENAME TO users_gone") // force a 500 that logs the error
	e.login(phone, password).want(http.StatusInternalServerError, "")

	if !strings.Contains(e.logs.String(), `"level":"ERROR"`) {
		t.Fatal("the failing request was not logged")
	}
	hash, _ := domain.HashToken(token)
	for name, secret := range map[string]string{
		"password": password, "wrong password": "sai mật khẩu bí mật", "token": token, "second token": second,
		"phone": phone, "token hash": string(hash[:]),
	} {
		if strings.Contains(e.logs.String(), secret) {
			t.Errorf("log contains the %s", name)
		}
	}
}

func TestRoutes_DeniedByDefault(t *testing.T) {
	e := newEnv(t)
	public := map[string]bool{}
	for _, r := range publicRoutes {
		public[r] = true
	}
	for _, route := range e.engine.Routes() {
		key := route.Method + " " + route.Path
		if public[key] {
			delete(public, key)
			continue
		}
		path := strings.TrimPrefix(route.Path, httpapi.BaseURL)
		// Also without a body: access is decided before the input is parsed.
		e.do(route.Method, path, "", nil).want(http.StatusUnauthorized, "UNAUTHENTICATED")
	}
	if len(public) != 0 {
		t.Errorf("public routes that do not exist: %v", public)
	}
}

func TestCrossOriginWritesAreRejected(t *testing.T) {
	e := newEnv(t)
	e.register(phone)
	body := `{"phone":"` + phone + `","password":"` + password + `"}`
	send := func(header, value string) int {
		req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(body))
		// What a plain HTML form on another site can send.
		req.Header.Set("Content-Type", "text/plain")
		req.Header.Set(header, value)
		rec := httptest.NewRecorder()
		e.engine.ServeHTTP(rec, req)
		return rec.Code
	}
	for _, h := range [][2]string{{"Sec-Fetch-Site", "cross-site"}, {"Sec-Fetch-Site", "same-site"}, {"Origin", "https://evil.example"}} {
		if got := send(h[0], h[1]); got != http.StatusForbidden {
			t.Errorf("%s: %s gives %d, want 403", h[0], h[1], got)
		}
	}
	for _, h := range [][2]string{{"Sec-Fetch-Site", "same-origin"}, {"Origin", "http://example.com"}, {"X-None", ""}} {
		if got := send(h[0], h[1]); got != http.StatusOK {
			t.Errorf("%s: %s gives %d, want 200", h[0], h[1], got)
		}
	}
}

func TestBodySizeIsLimited(t *testing.T) {
	e := newEnv(t)
	r := e.do("POST", "/auth/login", "", map[string]string{"phone": phone, "password": strings.Repeat("x", 2<<20)})
	if r.Code != http.StatusBadRequest {
		t.Errorf("status %d", r.Code)
	}
}

// TestTenantScope_BR02 exercises the middleware on a route of its own, since
// household endpoints come in a later step.
func TestTenantScope_BR02(t *testing.T) {
	e := newEnv(t)
	logger := slog.New(slog.DiscardHandler)
	e.engine = httpserver.NewEngine(logger, func(r *gin.Engine) {
		a, err := newAPI(context.Background(), e.d.App, logger, deps{
			clock: e.clock, hasher: testHasher(), cookies: auth.Cookies{Secure: true, TTL: domain.SessionTTL},
		})
		if err != nil {
			t.Fatal(err)
		}
		a.routes(r)
		g := r.Group("", a.authn, a.tenant)
		g.GET("/api/v1/probe/:householdId", func(c *gin.Context) {
			s, ok := tenant.ScopeFrom(c)
			if !ok {
				t.Error("no scope")
			}
			c.String(http.StatusOK, "%s %s %s %s", s.HouseholdID, s.UserID, s.StoreID, s.Role)
		})
		g.GET("/api/v1/stores/:storeId", func(c *gin.Context) { c.Status(http.StatusOK) })
	})
	token := e.register(phone)
	e.register("0902222222")
	user := e.scalar("SELECT id FROM users WHERE phone = $1", phone)
	hA := e.scalar("SELECT household_id FROM memberships WHERE user_id = $1", user)
	hB := e.scalar("SELECT household_id FROM memberships WHERE user_id <> $1", user)
	probe := func(id string) response { return e.do("GET", "/probe/"+id, token, nil) }
	expect := func(id, role string) {
		t.Helper()
		r := probe(id)
		if want := strings.Join([]string{id, user, uuid.Nil.String(), role}, " "); r.Code != 200 || r.Body.String() != want {
			t.Errorf("got %d %s, want %s", r.Code, r.Body, want)
		}
	}

	expect(hA, "OWNER")
	probe(hB).want(http.StatusForbidden, "FORBIDDEN")
	probe(kernel.NewID().String()).want(http.StatusForbidden, "FORBIDDEN")
	probe("not-a-uuid").want(http.StatusForbidden, "FORBIDDEN")
	probe(uuid.Nil.String()).want(http.StatusForbidden, "FORBIDDEN")
	e.do("GET", "/probe/"+hA, "", nil).want(http.StatusUnauthorized, "UNAUTHENTICATED")
	e.do("GET", "/stores/"+kernel.NewID().String(), token, nil).want(http.StatusForbidden, "FORBIDDEN")

	// In a second household, with two roles: the URL decides, the highest wins.
	add := "INSERT INTO memberships (id, household_id, user_id, store_id, role, created_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, now())"
	e.exec(add, hB, user, e.addStore(hB, "B1", false), "STAFF")
	expect(hB, "STAFF")
	e.exec(add, hB, user, e.addStore(hB, "B2", false), "MANAGER")
	expect(hB, "MANAGER")
	e.exec(add, hB, user, e.addStore(hB, "B3", false), "STAFF") // a lower role listed later changes nothing
	expect(hB, "MANAGER")
	expect(hA, "OWNER")

	var me httpapi.Me
	r := e.do("GET", "/me", token, nil)
	if err := json.Unmarshal(r.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if len(me.Households) != 2 || len(me.Households[0].Memberships)+len(me.Households[1].Memberships) != 4 {
		t.Errorf("me = %s", r.Body)
	}

	// UC-04: revoking takes effect at the very next request.
	e.exec("UPDATE memberships SET status = 'REVOKED', revoked_at = now(), revoked_by = user_id WHERE user_id = $1", user)
	probe(hA).want(http.StatusForbidden, "FORBIDDEN")
	probe(hB).want(http.StatusForbidden, "FORBIDDEN")
	if r := e.do("GET", "/me", token, nil); r.Code != 200 || !strings.Contains(r.Body.String(), `"households":[]`) {
		t.Errorf("me without households: %d %s", r.Code, r.Body)
	}
}

// storesOrNil keeps a nil *fakeStores from becoming a non-nil interface.
func storesOrNil(f *fakeStores) app.StoreDirectory {
	if f == nil {
		return nil
	}
	return f
}
