// Package tenant defines the scope of a request: which household and store it
// acts on, and who is acting with which role. M1 adds the middleware that
// resolves the scope from the URL and the user's memberships.
package tenant

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// Role is kernel.Role. The alias keeps tenant.Scope self-contained for callers;
// the type itself is in kernel because domain code may not import platform.
type Role = kernel.Role

// Roles.
const (
	RoleUnknown = kernel.RoleUnknown
	RoleOwner   = kernel.RoleOwner
	RoleManager = kernel.RoleManager
	RoleStaff   = kernel.RoleStaff
)

// Scope is the tenant context of a request. Use cases take it as an explicit
// parameter rather than reading it from context.Context, so every function
// that touches tenant data shows that in its signature.
type Scope struct {
	HouseholdID uuid.UUID
	StoreID     uuid.UUID // uuid.Nil for household-level requests
	UserID      uuid.UUID
	Role        Role
}

// ginKey is unexported so only this package can set the scope.
const ginKey = "familyshop.tenant_scope"

// SetScope stores s on the request. Only the tenant middleware calls it.
func SetScope(c *gin.Context, s Scope) { c.Set(ginKey, s) }

// ScopeFrom returns the scope of the request; ok is false if the tenant
// middleware did not run, which handlers must treat as an internal error.
//
// It takes a context.Context because generated strict handlers receive the
// *gin.Context as one, and gin resolves string keys in Value. Only HTTP
// adapters call it; use cases receive the Scope as a parameter.
func ScopeFrom(ctx context.Context) (s Scope, ok bool) {
	s, ok = ctx.Value(ginKey).(Scope)
	return s, ok
}
