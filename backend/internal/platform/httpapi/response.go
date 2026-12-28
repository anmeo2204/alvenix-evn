// Package httpapi implements the HTTP response contract and request middleware.
package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/shared/apperror"
	"golang-core/backend/internal/shared/requestid"
)

// NonNil returns an empty slice for nil so JSON encodes [] instead of null.
func NonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func Success(c *gin.Context, status int, data any) {
	if c.Writer.Written() {
		return
	}
	if status == http.StatusNoContent {
		c.Status(status)
		return
	}
	c.JSON(status, gin.H{"data": data})
}

// Fail records a failure for Middleware and stops remaining handlers.
// The caller must return immediately after calling Fail.
func Fail(c *gin.Context, err error) {
	if err == nil {
		err = apperror.New(apperror.Internal, "", nil)
	}
	_ = c.Error(err)
	c.Abort()
}

// MethodNotAllowed is an HTTP-only failure, not an application error category.
func MethodNotAllowed(c *gin.Context) { Fail(c, methodNotAllowed{}) }

type methodNotAllowed struct{}

func (methodNotAllowed) Error() string { return "method not allowed" }

type errorBody struct {
	Code    string                `json:"code"`
	Message string                `json:"message"`
	Details []apperror.FieldError `json:"details,omitempty"`
}

func describe(err error) (int, errorBody) {
	status, body := http.StatusInternalServerError, errorBody{Code: "INTERNAL_ERROR", Message: "Internal server error"}
	var method methodNotAllowed
	if errors.As(err, &method) {
		return http.StatusMethodNotAllowed, errorBody{Code: "METHOD_NOT_ALLOWED", Message: "Method not allowed"}
	}
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr == nil {
		return status, body
	}
	switch appErr.Kind {
	case apperror.Validation:
		status, body = 400, errorBody{Code: "VALIDATION_ERROR", Message: "Request validation failed", Details: appErr.Fields}
	case apperror.Unauthorized:
		status, body = 401, errorBody{Code: "UNAUTHORIZED", Message: "Unauthorized"}
	case apperror.Forbidden:
		status, body = 403, errorBody{Code: "FORBIDDEN", Message: "Forbidden"}
	case apperror.NotFound:
		status, body = 404, errorBody{Code: "NOT_FOUND", Message: "Resource not found"}
	case apperror.RateLimited:
		status, body = 429, errorBody{Code: "RATE_LIMITED", Message: "Too many requests"}
	case apperror.Conflict:
		status, body = 409, errorBody{Code: "CONFLICT", Message: "Resource conflict"}
	default:
		return status, body
	}
	if appErr.PublicMessage != "" {
		body.Message = appErr.PublicMessage
	}
	return status, body
}

func writeError(c *gin.Context, status int, body errorBody) {
	if c.Writer.Written() {
		return
	}
	c.JSON(status, struct {
		Error     errorBody `json:"error"`
		RequestID string    `json:"request_id"`
	}{body, requestid.FromContext(c.Request.Context())})
}
