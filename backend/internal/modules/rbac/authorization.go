package rbac

import (
	"context"
	"fmt"
)

// PermissionChecker reads the live role and permission tables on every call.
// The only role-name exception is RoleDeveloper, applied inside the PostgreSQL
// checker: holding that role allows every catalog permission with no mapping.
type PermissionChecker interface {
	// UserHasPermission reports whether any role assigned to the user maps to
	// the named permission, or the user holds the developer role.
	UserHasPermission(ctx context.Context, userID string, name Permission) (bool, error)
}

// AuthorizationService answers permission questions. Catalog permissions come
// from role mappings, except the developer role, which the checker allows
// without a mapping. There is no other role-name bypass.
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

// IsDeveloper reports whether the user holds the developer role. Checkers that
// cannot tell (test fakes) answer false.
func (s *AuthorizationService) IsDeveloper(ctx context.Context, userID string) (bool, error) {
	d, ok := s.checker.(interface {
		IsDeveloper(context.Context, string) (bool, error)
	})
	if !ok || userID == "" {
		return false, nil
	}
	return d.IsDeveloper(ctx, userID)
}

// EffectivePermissions reads live authorization in catalog declaration order.
// A failed check discards the entire snapshot; no grants returns a non-nil slice.
func (s *AuthorizationService) EffectivePermissions(ctx context.Context, userID string) ([]string, error) {
	permissions := make([]string, 0)
	for _, def := range Catalog() {
		allowed, err := s.HasPermission(ctx, userID, def.Name)
		if err != nil {
			return nil, err
		}
		if allowed {
			permissions = append(permissions, string(def.Name))
		}
	}
	return permissions, nil
}
