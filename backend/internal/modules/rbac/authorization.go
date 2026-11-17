package rbac

import (
	"context"
	"fmt"
)

// PermissionChecker reads the live role and permission tables on every call and
// must not special-case any role name.
type PermissionChecker interface {
	// UserHasPermission reports whether any role assigned to the user maps to
	// the named permission.
	UserHasPermission(ctx context.Context, userID string, name Permission) (bool, error)
}

// AuthorizationService answers permission questions. Permissions are granted
// only through role mappings; there is no default and no role-name bypass.
type AuthorizationService struct{ checker PermissionChecker }

func NewAuthorizationService(checker PermissionChecker) *AuthorizationService {
	return &AuthorizationService{checker: checker}
}

// HasPermission reports whether the user holds p through the union of all their
// roles. A permission outside the code catalog or an empty user id is denied
// without a database call. A checker error is returned wrapped with %w and is
// never turned into false, so callers can fail closed.
func (s *AuthorizationService) HasPermission(ctx context.Context, userID string, p Permission) (bool, error) {
	if userID == "" || !IsCataloged(p) {
		return false, nil
	}
	ok, err := s.checker.UserHasPermission(ctx, userID, p)
	if err != nil {
		return false, fmt.Errorf("check permission: %w", err)
	}
	return ok, nil
}
