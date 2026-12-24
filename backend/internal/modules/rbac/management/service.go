package management

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/shared/apperror"
)

const maxNameRunes = 100

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Service struct{ repo Repository }

func NewService(repo Repository) *Service { return &Service{repo: repo} }

// RoleInput carries the client fields of a role request; nil means not sent.
type RoleInput struct {
	Name        *string
	Description *string
}

// NormalizeID returns the lower-case id, or a validation error on field "id".
// Handlers call it before decoding the body.
func NormalizeID(id string) (string, error) {
	if !uuidPattern.MatchString(id) {
		return "", invalid([]apperror.FieldError{{Field: "id", Code: "uuid"}})
	}
	return strings.ToLower(id), nil
}

// ListPermissions returns the catalog sorted by name. It does not use the database.
func (s *Service) ListPermissions() []PermissionItem {
	defs := rbac.Catalog()
	items := make([]PermissionItem, 0, len(defs))
	for _, d := range defs {
		items = append(items, PermissionItem{Name: string(d.Name), Description: d.Description})
	}
	slices.SortFunc(items, func(a, b PermissionItem) int { return strings.Compare(a.Name, b.Name) })
	return items
}

func (s *Service) ListRoles(ctx context.Context) ([]Role, error) {
	var out []Role
	err := s.repo.InManagementTx(ctx, func(tx Tx) error {
		roles, err := tx.ListRoles(ctx)
		out = roles
		return err
	})
	if err != nil {
		return nil, translate("list roles", err)
	}
	return nonNil(out), nil
}

// CreateRole creates a custom role. The name is required.
func (s *Service) CreateRole(ctx context.Context, in RoleInput) (Role, error) {
	var fields []apperror.FieldError
	name := ""
	if in.Name == nil {
		fields = append(fields, apperror.FieldError{Field: "name", Code: "required"})
	} else {
		var code string
		if name, code = checkName(*in.Name); code != "" {
			fields = append(fields, apperror.FieldError{Field: "name", Code: code})
		}
	}
	description := ""
	if in.Description != nil {
		description = *in.Description
		fields = appendField(fields, "description", checkDescription(description))
	}
	if len(fields) > 0 {
		return Role{}, invalid(fields)
	}
	if reservedName(name) {
		return Role{}, nameConflict(nil)
	}
	var out Role
	err := s.repo.InMutationTx(ctx, "", []rbac.Permission{rbac.RolesManage}, func(tx Tx) error {
		id, err := tx.InsertRole(ctx, name, description)
		if err != nil {
			return err
		}
		out, err = tx.RoleByID(ctx, id)
		return err
	})
	if err != nil {
		return Role{}, translate("create role", err)
	}
	return out, nil
}

// UpdateRole changes the sent fields of a custom role. At least one field must
// be sent. System roles are never changed.
func (s *Service) UpdateRole(ctx context.Context, id string, in RoleInput) (Role, error) {
	id, err := NormalizeID(id)
	if err != nil {
		return Role{}, err
	}
	if in.Name == nil && in.Description == nil {
		return Role{}, invalid(nil)
	}
	var fields []apperror.FieldError
	var name *string
	if in.Name != nil {
		trimmed, code := checkName(*in.Name)
		fields = appendField(fields, "name", code)
		name = &trimmed
	}
	if in.Description != nil {
		fields = appendField(fields, "description", checkDescription(*in.Description))
	}
	if len(fields) > 0 {
		return Role{}, invalid(fields)
	}
	var out Role
	err = s.repo.InMutationTx(ctx, "", []rbac.Permission{rbac.RolesManage}, func(tx Tx) error {
		if err := lockCustomRole(ctx, tx, id, "System roles cannot be modified"); err != nil {
			return err
		}
		if err := requireRoleInScope(ctx, tx, id); err != nil {
			return err
		}
		if name != nil && reservedName(*name) {
			return nameConflict(nil)
		}
		if err := tx.UpdateRole(ctx, id, name, in.Description); err != nil {
			return err
		}
		out, err = tx.RoleByID(ctx, id)
		return err
	})
	if err != nil {
		return Role{}, translate("update role", err)
	}
	return out, nil
}

// DeleteRole deletes a custom role that no user holds.
func (s *Service) DeleteRole(ctx context.Context, id string) error {
	id, err := NormalizeID(id)
	if err != nil {
		return err
	}
	err = s.repo.InMutationTx(ctx, "", []rbac.Permission{rbac.RolesManage}, func(tx Tx) error {
		if err := lockCustomRole(ctx, tx, id, "System roles cannot be deleted"); err != nil {
			return err
		}
		if err := requireRoleInScope(ctx, tx, id); err != nil {
			return err
		}
		assigned, err := tx.RoleAssigned(ctx, id)
		if err != nil {
			return err
		}
		if assigned {
			return apperror.New(apperror.Conflict, "Role is still assigned to users", nil)
		}
		return tx.DeleteRole(ctx, id)
	})
	if err != nil {
		return translate("delete role", err)
	}
	return nil
}

// ReplaceRolePermissions replaces the permissions of a custom role the actor
// does not hold. An empty list is valid.
func (s *Service) ReplaceRolePermissions(ctx context.Context, actorID, id string, permissions []string) (Role, error) {
	if p, ok := identity.PrincipalFromContext(ctx); ok && !strings.EqualFold(p.User.ID, actorID) {
		return Role{}, apperror.New(apperror.Forbidden, "Actor does not match session", nil)
	}
	id, err := NormalizeID(id)
	if err != nil {
		return Role{}, err
	}
	if fields := checkPermissions(permissions); len(fields) > 0 {
		return Role{}, invalid(fields)
	}
	var out Role
	err = s.repo.InMutationTx(ctx, "", []rbac.Permission{rbac.RolesManage}, func(tx Tx) error {
		if err := lockCustomRole(ctx, tx, id, "System roles cannot be modified"); err != nil {
			return err
		}
		held, err := tx.HasRole(ctx, actorID, id)
		if err != nil {
			return err
		}
		if held {
			return apperror.New(apperror.Forbidden, "You cannot change the permissions of a role you hold", nil)
		}
		scope, err := actorScope(ctx, tx, actorID)
		if err != nil {
			return err
		}
		current, err := tx.RoleByID(ctx, id)
		if err != nil {
			return err
		}
		// Both what is added and what is removed must be within the actor's scope.
		if !scope.covers(symmetricDiff(current.Permissions, permissions)) {
			return outOfScope()
		}
		if err := tx.ReplaceRolePermissions(ctx, id, nonNilStrings(permissions)); err != nil {
			return err
		}
		out, err = tx.RoleByID(ctx, id)
		return err
	})
	if err != nil {
		return Role{}, translate("replace role permissions", err)
	}
	return out, nil
}

// UserRoles lists the roles of a user.
func (s *Service) UserRoles(ctx context.Context, userID string) ([]Role, error) {
	userID, err := NormalizeID(userID)
	if err != nil {
		return nil, err
	}
	var out []Role
	err = s.repo.InManagementTx(ctx, func(tx Tx) error {
		exists, err := tx.UserExists(ctx, userID)
		if err != nil {
			return err
		}
		if !exists {
			return ErrUserNotFound
		}
		out, err = tx.UserRoles(ctx, userID)
		return err
	})
	if err != nil {
		return nil, translate("list user roles", err)
	}
	return nonNil(out), nil
}

// ReplaceUserRoles replaces the roles of a user and returns the new list.
//
// The repository first locks system admin, then ordered actor/target users and
// revalidates the exact principal session and live permissions. Requested roles
// are locked in UUID order before replacement and the shared post-write invariant.
func (s *Service) ReplaceUserRoles(ctx context.Context, actorID, userID string, roleIDs []string) ([]Role, error) {
	if p, ok := identity.PrincipalFromContext(ctx); ok && !strings.EqualFold(p.User.ID, actorID) {
		return nil, apperror.New(apperror.Forbidden, "Actor does not match session", nil)
	}
	userID, err := NormalizeID(userID)
	if err != nil {
		return nil, err
	}
	ids, fields := checkRoleIDs(roleIDs)
	if len(fields) > 0 {
		return nil, invalid(fields)
	}
	// Self-service is refused before any database access, also when the
	// request would change nothing.
	if userID == strings.ToLower(actorID) {
		return nil, apperror.New(apperror.Forbidden, "You cannot change your own roles", nil)
	}
	var out []Role
	err = s.repo.InMutationTx(ctx, userID, []rbac.Permission{rbac.UsersRolesManage}, func(tx Tx) error {
		if err := tx.LockUser(ctx, userID); err != nil {
			return err
		}
		found, err := tx.LockRoles(ctx, ids)
		if err != nil {
			return err
		}
		if found < len(ids) {
			return invalid([]apperror.FieldError{{Field: "roles", Code: "exists"}})
		}
		roles, err := tx.ListRoles(ctx)
		if err != nil {
			return err
		}
		current, err := tx.UserRoles(ctx, userID)
		if err != nil {
			return err
		}
		for _, role := range append(current, roles...) {
			if strings.EqualFold(role.Name, rbac.RoleDeveloper) && (slices.Contains(ids, role.ID) || slices.ContainsFunc(current, func(r Role) bool { return r.ID == role.ID })) {
				return apperror.New(apperror.Forbidden, "Developer accounts and roles cannot be managed", nil)
			}
		}
		scope, err := actorScope(ctx, tx, actorID)
		if err != nil {
			return err
		}
		if !scope.developer {
			// Every role added or removed must lie within the actor's scope.
			changed := symmetricDiff(roleIDsOf(current), ids)
			for _, role := range roles {
				if slices.Contains(changed, role.ID) && !scope.covers(role.Permissions) {
					return outOfScope()
				}
			}
		}
		if err := tx.ReplaceUserRoles(ctx, userID, ids); err != nil {
			return err
		}
		out, err = tx.UserRoles(ctx, userID)
		return err
	})
	if err != nil {
		return nil, translate("replace user roles", err)
	}
	return nonNil(out), nil
}

// lockCustomRole locks the role and rejects a missing one (404) and a system
// role (403), in that order.
func lockCustomRole(ctx context.Context, tx Tx, id, forbiddenMessage string) error {
	isSystem, err := tx.LockRole(ctx, id)
	if err != nil {
		return err
	}
	role, err := tx.RoleByID(ctx, id)
	if err != nil {
		return err
	}
	if isSystem || strings.EqualFold(role.Name, rbac.RoleDeveloper) {
		return apperror.New(apperror.Forbidden, forbiddenMessage, nil)
	}
	return nil
}

// checkName returns the trimmed name and an error code, or "".
func checkName(raw string) (name, code string) {
	name = strings.TrimSpace(raw)
	switch {
	case name == "":
		return name, "min"
	case utf8.RuneCountInString(name) > maxNameRunes:
		return name, "max"
	case strings.ContainsRune(name, 0):
		return name, "format"
	}
	return name, ""
}

// checkDescription rejects NUL, which PostgreSQL text cannot hold.
func checkDescription(description string) string {
	if strings.ContainsRune(description, 0) {
		return "format"
	}
	return ""
}

// reservedName reports whether the name is developer in any letter case. The
// API cannot create or rename a role to it; RoleSeeder or permission-sync
// -grant-developer inserts it directly.
func reservedName(name string) bool { return strings.EqualFold(name, rbac.RoleDeveloper) }

// checkPermissions applies the stateless rules to a permission list: no
// duplicates and every name in the catalog. Who may grant what is the actor
// scope's job. One entry per distinct code.
func checkPermissions(permissions []string) []apperror.FieldError {
	var fields []apperror.FieldError
	add := func(code string) {
		f := apperror.FieldError{Field: "permissions", Code: code}
		if !slices.Contains(fields, f) {
			fields = append(fields, f)
		}
	}
	seen := make(map[string]bool, len(permissions))
	for _, name := range permissions {
		if seen[name] {
			add("unique")
		}
		seen[name] = true
		p := rbac.Permission(name)
		if !rbac.IsCataloged(p) {
			add("oneof")
		}
	}
	return fields
}

// checkRoleIDs validates the format and uniqueness (ignoring case) of role ids
// and returns them lower-cased.
func checkRoleIDs(roleIDs []string) ([]string, []apperror.FieldError) {
	var fields []apperror.FieldError
	add := func(code string) {
		f := apperror.FieldError{Field: "roles", Code: code}
		if !slices.Contains(fields, f) {
			fields = append(fields, f)
		}
	}
	ids := make([]string, 0, len(roleIDs))
	seen := make(map[string]bool, len(roleIDs))
	for _, raw := range roleIDs {
		if !uuidPattern.MatchString(raw) {
			add("uuid")
			continue
		}
		id := strings.ToLower(raw)
		if seen[id] {
			add("unique")
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, fields
}

func appendField(fields []apperror.FieldError, field, code string) []apperror.FieldError {
	if code == "" {
		return fields
	}
	return append(fields, apperror.FieldError{Field: field, Code: code})
}

func invalid(fields []apperror.FieldError) *apperror.Error {
	err := apperror.New(apperror.Validation, "", nil)
	err.Fields = fields
	return err
}

func nameConflict(cause error) *apperror.Error {
	return apperror.New(apperror.Conflict, "Role name already exists", cause)
}

func nonNil(roles []Role) []Role {
	if roles == nil {
		return []Role{}
	}
	return roles
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// translate maps repository sentinels to application errors and passes an
// *apperror.Error through unchanged. Anything else becomes a 500 whose cause
// stays available for errors.Is/As only.
func translate(operation string, err error) error {
	var appErr *apperror.Error
	switch {
	case errors.As(err, &appErr):
		return appErr
	case errors.Is(err, ErrRoleNotFound):
		return apperror.New(apperror.NotFound, "Role not found", err)
	case errors.Is(err, ErrUserNotFound):
		return apperror.New(apperror.NotFound, "User not found", err)
	case errors.Is(err, ErrNameTaken):
		return nameConflict(err)
	default:
		return apperror.New(apperror.Internal, "", fmt.Errorf("%s: %w", operation, err))
	}
}

// protectedPermissions grant administration itself. Only developer grants them.
var protectedPermissions = []rbac.Permission{rbac.RolesManage, rbac.UsersRolesManage, rbac.UsersManage, rbac.UsersCredentialsManage}

// scope is what the acting user may grant or take away: everything for
// developer; otherwise exactly the permissions they hold, minus the protected ones.
type scope struct {
	developer bool
	held      map[string]bool
}

func (s scope) covers(permissions []string) bool {
	if s.developer {
		return true
	}
	for _, p := range permissions {
		if !rbac.IsCataloged(rbac.Permission(p)) {
			continue // grants nothing; adding one is already refused by checkPermissions
		}
		if !s.held[p] || slices.Contains(protectedPermissions, rbac.Permission(p)) {
			return false
		}
	}
	return true
}

// actorScope reads the live scope of the actor inside the transaction. The
// repository has already locked and revalidated the actor's session.
func actorScope(ctx context.Context, tx Tx, actorID string) (scope, error) {
	dev, err := tx.IsDeveloper(ctx, actorID)
	if err != nil || dev {
		return scope{developer: dev}, err
	}
	held := map[string]bool{}
	for _, d := range rbac.Catalog() {
		ok, err := tx.HasPermission(ctx, actorID, d.Name)
		if err != nil {
			return scope{}, err
		}
		held[string(d.Name)] = ok
	}
	return scope{held: held}, nil
}

// requireRoleInScope refuses to rename or delete a role that grants more than
// the actor may grant (for example a peer administrator role).
func requireRoleInScope(ctx context.Context, tx Tx, id string) error {
	var actorID string // no principal: an empty actor has no scope (fail closed)
	if p, ok := identity.PrincipalFromContext(ctx); ok {
		actorID = p.User.ID
	}
	sc, err := actorScope(ctx, tx, actorID)
	if err != nil {
		return err
	}
	role, err := tx.RoleByID(ctx, id)
	if err != nil {
		return err
	}
	if !sc.covers(role.Permissions) {
		return outOfScope()
	}
	return nil
}

func outOfScope() *apperror.Error {
	return apperror.New(apperror.Forbidden, "Only developer can grant permissions you do not hold or administration permissions", nil)
}

// symmetricDiff returns the values in exactly one of a and b.
func symmetricDiff(a, b []string) []string {
	var out []string
	for _, v := range a {
		if !slices.Contains(b, v) {
			out = append(out, v)
		}
	}
	for _, v := range b {
		if !slices.Contains(a, v) {
			out = append(out, v)
		}
	}
	return out
}

func roleIDsOf(roles []Role) []string {
	ids := make([]string, len(roles))
	for i, r := range roles {
		ids[i] = r.ID
	}
	return ids
}
