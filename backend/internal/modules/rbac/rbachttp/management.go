package rbachttp

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/management"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

const maxBodyBytes = 1 << 20

// ManagementHandler serves the RBAC management API under /api/v1.
type ManagementHandler struct {
	service *management.Service
	auth    gin.HandlerFunc
	csrf    gin.HandlerFunc
	authz   Authorizer
}

// NewManagementHandler takes the session middleware from cmd/api: auth is
// Auth(), csrf is CSRF(). authz decides the roles.* and users.roles.*
// permissions and is normally an *rbac.AuthorizationService.
func NewManagementHandler(service *management.Service, auth, csrf gin.HandlerFunc, authz Authorizer) *ManagementHandler {
	return &ManagementHandler{service: service, auth: auth, csrf: csrf, authz: authz}
}

// noStore marks every management response as uncacheable. It runs before auth
// and csrf so their 401 and 403 responses carry the header too.
func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Next()
}

// Register mounts /permissions, /roles and /users/:id/roles. Reads run noStore,
// auth, RequirePermission, then the handler. POST, PATCH, PUT and DELETE run
// noStore, auth, csrf, RequirePermission, then the handler, so CSRF and Origin
// are checked before the authorizer is consulted and authorization runs before
// ID and body validation.
func (h *ManagementHandler) Register(api *gin.RouterGroup) {
	permissions := api.Group("/permissions", noStore, h.auth)
	permissions.GET("", h.require(rbac.RolesRead), h.listPermissions)

	roles := api.Group("/roles", noStore, h.auth)
	roles.GET("", h.require(rbac.RolesRead), h.listRoles)
	roles.POST("", h.csrf, h.require(rbac.RolesManage), h.createRole)
	roles.PATCH("/:id", h.csrf, h.require(rbac.RolesManage), h.updateRole)
	roles.DELETE("/:id", h.csrf, h.require(rbac.RolesManage), h.deleteRole)
	roles.PUT("/:id/permissions", h.csrf, h.require(rbac.RolesManage), h.replaceRolePermissions)

	users := api.Group("/users", noStore, h.auth)
	users.GET("/:id/roles", h.require(rbac.UsersRolesRead), h.userRoles)
	users.PUT("/:id/roles", h.csrf, h.require(rbac.UsersRolesManage), h.replaceUserRoles)
}

func (h *ManagementHandler) require(p rbac.Permission) gin.HandlerFunc {
	return RequirePermission(h.authz, p)
}

type permissionResponse struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type roleResponse struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsSystem    bool      `json:"is_system"`
	Permissions []string  `json:"permissions"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func presentRole(r management.Role) roleResponse {
	permissions := r.Permissions
	if permissions == nil {
		permissions = []string{}
	}
	return roleResponse{
		ID: r.ID, Name: r.Name, Description: r.Description, IsSystem: r.IsSystem,
		Permissions: permissions, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
	}
}

func presentRoles(roles []management.Role) []roleResponse {
	out := make([]roleResponse, 0, len(roles))
	for _, r := range roles {
		out = append(out, presentRole(r))
	}
	return out
}

// roleRequest lists only the client-controlled fields, so id, is_system,
// permissions, timestamps and unknown keys are ignored by decoding. Each field
// keeps its raw JSON so an absent key (nil), JSON null and a value stay
// distinguishable.
type roleRequest struct {
	Name        json.RawMessage `json:"name"`
	Description json.RawMessage `json:"description"`
}

type permissionsRequest struct {
	Permissions json.RawMessage `json:"permissions"`
}

type userRolesRequest struct {
	Roles json.RawMessage `json:"roles"`
}

func (h *ManagementHandler) listPermissions(c *gin.Context) {
	items := h.service.ListPermissions()
	out := make([]permissionResponse, 0, len(items))
	for _, item := range items {
		out = append(out, permissionResponse{Name: item.Name, Description: item.Description})
	}
	httpapi.Success(c, http.StatusOK, out)
}

func (h *ManagementHandler) listRoles(c *gin.Context) {
	roles, err := h.service.ListRoles(c.Request.Context())
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentRoles(roles))
}

// bindRole reads the body of POST and PATCH /roles.
func bindRole(c *gin.Context) (management.RoleInput, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input roleRequest
	if err := httpapi.BindJSON(c, &input); err != nil {
		return management.RoleInput{}, err
	}
	var fields []apperror.FieldError
	in := management.RoleInput{
		Name:        optionalString("name", input.Name, &fields),
		Description: optionalString("description", input.Description, &fields),
	}
	if len(fields) > 0 {
		return management.RoleInput{}, validation(fields)
	}
	return in, nil
}

func (h *ManagementHandler) createRole(c *gin.Context) {
	in, err := bindRole(c)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	created, err := h.service.CreateRole(c.Request.Context(), in)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusCreated, presentRole(created))
}

func (h *ManagementHandler) updateRole(c *gin.Context) {
	id, err := management.NormalizeID(c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	in, err := bindRole(c)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	updated, err := h.service.UpdateRole(c.Request.Context(), id, in)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentRole(updated))
}

func (h *ManagementHandler) deleteRole(c *gin.Context) {
	if err := h.service.DeleteRole(c.Request.Context(), c.Param("id")); err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusNoContent, nil)
}

// actorID is the authenticated user. RequirePermission has already rejected
// requests without a principal.
func actorID(c *gin.Context) (string, bool) {
	principal, ok := identity.PrincipalFromContext(c.Request.Context())
	if !ok {
		httpapi.Fail(c, apperror.New(apperror.Unauthorized, "", nil))
		return "", false
	}
	return principal.User.ID, true
}

func (h *ManagementHandler) replaceRolePermissions(c *gin.Context) {
	id, err := management.NormalizeID(c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input permissionsRequest
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	permissions, err := stringList("permissions", input.Permissions)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	actor, ok := actorID(c)
	if !ok {
		return
	}
	updated, err := h.service.ReplaceRolePermissions(c.Request.Context(), actor, id, permissions)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentRole(updated))
}

func (h *ManagementHandler) userRoles(c *gin.Context) {
	roles, err := h.service.UserRoles(c.Request.Context(), c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentRoles(roles))
}

func (h *ManagementHandler) replaceUserRoles(c *gin.Context) {
	id, err := management.NormalizeID(c.Param("id"))
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var input userRolesRequest
	if err := httpapi.BindJSON(c, &input); err != nil {
		httpapi.Fail(c, err)
		return
	}
	roles, err := stringList("roles", input.Roles)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	actor, ok := actorID(c)
	if !ok {
		return
	}
	updated, err := h.service.ReplaceUserRoles(c.Request.Context(), actor, id, roles)
	if err != nil {
		httpapi.Fail(c, err)
		return
	}
	httpapi.Success(c, http.StatusOK, presentRoles(updated))
}

func validation(fields []apperror.FieldError) *apperror.Error {
	err := apperror.New(apperror.Validation, "", nil)
	err.Fields = fields
	return err
}

// optionalString returns nil for an absent key and the decoded string
// otherwise. JSON null records code "required" and a non-string value code
// "type", both against the field name; the value is never echoed.
func optionalString(name string, raw json.RawMessage, fields *[]apperror.FieldError) *string {
	if raw == nil {
		return nil
	}
	if string(raw) == "null" {
		*fields = append(*fields, apperror.FieldError{Field: name, Code: "required"})
		return nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		*fields = append(*fields, apperror.FieldError{Field: name, Code: "type"})
		return nil
	}
	return &value
}

// stringList decodes a required JSON array of strings. An absent key or null
// is "required"; anything that is not an array, or an element that is not a
// string, is "type". An empty array is a valid empty list. Values are never
// echoed.
func stringList(name string, raw json.RawMessage) ([]string, error) {
	fail := func(code string) error {
		return validation([]apperror.FieldError{{Field: name, Code: code}})
	}
	if raw == nil || string(raw) == "null" {
		return nil, fail("required")
	}
	var elements []json.RawMessage
	if err := json.Unmarshal(raw, &elements); err != nil {
		return nil, fail("type")
	}
	out := make([]string, 0, len(elements))
	for _, element := range elements {
		var value string
		// null would decode into "" without an error, so reject it explicitly.
		if string(element) == "null" || json.Unmarshal(element, &value) != nil {
			return nil, fail("type")
		}
		out = append(out, value)
	}
	return out, nil
}
