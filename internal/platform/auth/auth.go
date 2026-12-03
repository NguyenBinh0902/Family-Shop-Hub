// Package auth authenticates requests with session cookies backed by the
// database (ADR-0001, NFR-06).
package auth

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/problem"
)

// ErrUnauthenticated reports a request without a valid session.
var ErrUnauthenticated = &kernel.Error{
	Code:    "UNAUTHENTICATED",
	Kind:    kernel.ErrorKindUnauthenticated,
	Message: "Bạn chưa đăng nhập hoặc phiên đã hết hạn.",
}

// ErrCrossOrigin reports a state-changing request sent by another website.
var ErrCrossOrigin = &kernel.Error{
	Code:    "CROSS_ORIGIN",
	Kind:    kernel.ErrorKindForbidden,
	Message: "Yêu cầu không đến từ ứng dụng.",
}

// Principal is the authenticated user of a request.
type Principal struct {
	UserID      uuid.UUID
	SessionHash [sha256.Size]byte
	// Renewed means the session was extended, so the cookie must be too.
	Renewed bool
}

// Authenticator resolves a session token to the user it belongs to, or
// returns ErrUnauthenticated.
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (Principal, error)
}

// Cookies builds session cookies.
type Cookies struct {
	// Secure restricts the cookie to HTTPS. It is off only in development, to
	// allow testing from a phone on the local network.
	Secure bool
	// TTL is the session lifetime.
	TTL time.Duration
}

// Name returns the cookie name. Browsers accept the __Host- prefix only on a
// Secure cookie for exactly this host, so no subdomain can plant one.
func (c Cookies) Name() string {
	if c.Secure {
		return "__Host-session"
	}
	return "session"
}

// Session returns the cookie that carries token.
func (c Cookies) Session(token string) *http.Cookie { return c.cookie(token, int(c.TTL.Seconds())) }

// Cleared returns a cookie that deletes the session cookie.
func (c Cookies) Cleared() *http.Cookie { return c.cookie("", -1) }

func (c Cookies) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: c.Name(), Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: c.Secure, SameSite: http.SameSiteStrictMode,
	}
}

const ginKey = "familyshop.principal"

// PrincipalFrom returns the authenticated user of the request. Like
// tenant.ScopeFrom, only HTTP adapters call it.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ginKey).(Principal)
	return p, ok
}

// Middleware requires a session on every route except the public ones, given
// as "METHOD /full/path". Denying by default means an endpoint added later
// without thinking about access answers 401 instead of being open.
//
// It also rejects cross-origin writes. SameSite=Strict already keeps the
// cookie out of them, but not on public routes: another site could otherwise
// log a visitor into an account of its choosing.
func Middleware(a Authenticator, cookies Cookies, public []string, logger *slog.Logger) gin.HandlerFunc {
	isPublic := make(map[string]bool, len(public))
	for _, route := range public {
		isPublic[route] = true
	}
	origin := http.NewCrossOriginProtection()

	return func(c *gin.Context) {
		if err := origin.Check(c.Request); err != nil {
			problem.Write(c, logger, ErrCrossOrigin, http.StatusForbidden)
			return
		}
		if isPublic[c.Request.Method+" "+c.FullPath()] {
			return
		}
		cookie, err := c.Request.Cookie(cookies.Name())
		if err != nil {
			problem.Write(c, logger, ErrUnauthenticated, http.StatusUnauthorized)
			return
		}
		p, err := a.Authenticate(c.Request.Context(), cookie.Value)
		if err != nil {
			problem.Write(c, logger, err, http.StatusInternalServerError)
			return
		}
		if p.Renewed {
			http.SetCookie(c.Writer, cookies.Session(cookie.Value))
		}
		c.Set(ginKey, p)
	}
}
