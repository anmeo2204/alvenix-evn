// Package rbachttp adapts the RBAC authorization service to Gin.
//
// Middleware order on an authenticated mutation route:
//
//	auth.Auth() -> auth.CSRF() -> rbachttp.RequirePermission(...) -> handler
package rbachttp

import (
	"context"
	"fmt"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

// Authorizer is implemented by *rbac.AuthorizationService.
type Authorizer interface {
	HasPermission(ctx context.Context, userID string, p rbac.Permission) (bool, error)
}

// RequirePermission allows the request only when the authenticated principal
// holds perm. It panics at construction when perm is not in the catalog, so a
// typo fails at startup. Without a principal it responds 401, without the
// permission 403, and on any service error 500 (fail closed).
func RequirePermission(svc Authorizer, perm rbac.Permission) gin.HandlerFunc {
	if !rbac.IsCataloged(perm) {
		panic(fmt.Sprintf("rbachttp: permission %q is not in the catalog", string(perm)))
	}
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		principal, ok := identity.PrincipalFromContext(ctx)
		if !ok {
			httpapi.Fail(c, apperror.New(apperror.Unauthorized, "", nil))
			return
		}
		allowed, err := svc.HasPermission(ctx, principal.User.ID, perm)
		if err != nil {
			httpapi.Fail(c, apperror.New(apperror.Internal, "", err))
			return
		}
		if !allowed {
			httpapi.Fail(c, apperror.New(apperror.Forbidden, "", nil))
			return
		}
		c.Next()
	}
}
