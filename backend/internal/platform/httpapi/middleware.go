package httpapi

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"golang-core/backend/internal/shared/apperror"
	"golang-core/backend/internal/shared/requestid"
)

// Middleware assigns a server-generated ID, handles failures/recovery and logs
// one access event plus at most one failure event per request. It must run first.
func Middleware(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := rand.Text()
		c.Request = c.Request.WithContext(requestid.WithContext(c.Request.Context(), id))
		c.Header("X-Request-ID", id)
		started := time.Now()
		defer func() {
			panicValue := recover()
			var err error
			if panicValue != nil {
				// Do not retain/log panic values, which can contain credentials or bodies.
				err = apperror.New(apperror.Internal, "", nil)
				c.Abort()
			} else if last := c.Errors.Last(); last != nil {
				err = last.Err
			}
			if err != nil {
				status, body := describe(err)
				message := "HTTP request failed"
				if panicValue != nil {
					message = "HTTP panic recovered"
				}
				level := slog.LevelWarn
				if status >= 500 {
					level = slog.LevelError
				}
				args := []any{"request_id", id, "route", c.FullPath(), "code", body.Code, "error_type", fmt.Sprintf("%T", err)}
				if status == 500 && panicValue == nil {
					args = append(args, diagnostics(err)...)
				}
				logger.Log(c.Request.Context(), level, message, args...)
				writeError(c, status, body)
			}
			logger.Info("HTTP request", "request_id", id, "method", c.Request.Method, "route", c.FullPath(), "status", c.Writer.Status(), "duration", time.Since(started))
		}()
		c.Next()
	}
}

var (
	sqlstatePattern   = regexp.MustCompile(`^[0-9A-Z]{5}$`)
	constraintPattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)
)

// diagnostics returns extra log attributes for a 500 failure. It logs only the
// Go type name of the deepest cause and the PostgreSQL SQLSTATE and constraint
// name when they match strict patterns. It never reads Error() of any cause or
// any other PgError field, which can contain data, SQL or credentials.
func diagnostics(err error) []any {
	var attrs []any
	deepest := err
	for next := errors.Unwrap(deepest); next != nil; next = errors.Unwrap(deepest) {
		deepest = next
	}
	if _, isApp := deepest.(*apperror.Error); !isApp {
		attrs = append(attrs, "cause_type", fmt.Sprintf("%T", deepest))
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr != nil {
		if sqlstatePattern.MatchString(pgErr.Code) {
			attrs = append(attrs, "sqlstate", pgErr.Code)
		}
		if constraintPattern.MatchString(pgErr.ConstraintName) {
			attrs = append(attrs, "constraint", pgErr.ConstraintName)
		}
	}
	return attrs
}
