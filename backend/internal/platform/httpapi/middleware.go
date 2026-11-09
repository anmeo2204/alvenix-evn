package httpapi

import (
	"crypto/rand"
	"fmt"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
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
				logger.Log(c.Request.Context(), level, message, "request_id", id, "route", c.FullPath(), "code", body.Code, "error_type", fmt.Sprintf("%T", err))
				writeError(c, status, body)
			}
			logger.Info("HTTP request", "request_id", id, "method", c.Request.Method, "route", c.FullPath(), "status", c.Writer.Status(), "duration", time.Since(started))
		}()
		c.Next()
	}
}
