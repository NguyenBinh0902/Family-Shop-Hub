package tenant

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/auth"
	"familyshop-hub/internal/platform/problem"
)

// ErrForbidden reports a household or store the user has no access to. It is
// the same whether or not it exists.
var ErrForbidden = &kernel.Error{
	Code:    "FORBIDDEN",
	Kind:    kernel.ErrorKindForbidden,
	Message: "Bạn không có quyền thực hiện thao tác này.",
}

// Resolver turns the household in a URL into a scope, or returns ErrForbidden.
// It reads the memberships on every request, so revoking one takes effect at
// the next request (UC-04).
type Resolver interface {
	ResolveHousehold(ctx context.Context, userID, householdID uuid.UUID) (Scope, error)
}

// Middleware resolves the scope of routes with a :householdId parameter. It
// runs after auth.Middleware.
func Middleware(r Resolver, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Store routes come with M2. Until then refuse them rather than let
		// one through without a scope.
		if _, ok := c.Params.Get("storeId"); ok {
			problem.Write(c, logger, ErrForbidden, http.StatusForbidden)
			return
		}
		raw, ok := c.Params.Get("householdId")
		if !ok {
			return
		}
		p, ok := auth.PrincipalFrom(c)
		if !ok {
			problem.Write(c, logger, auth.ErrUnauthenticated, http.StatusUnauthorized)
			return
		}
		householdID, err := uuid.Parse(raw)
		if err != nil || householdID == uuid.Nil {
			problem.Write(c, logger, ErrForbidden, http.StatusForbidden)
			return
		}
		scope, err := r.ResolveHousehold(c.Request.Context(), p.UserID, householdID)
		if err != nil {
			problem.Write(c, logger, err, http.StatusInternalServerError)
			return
		}
		SetScope(c, scope)
	}
}
