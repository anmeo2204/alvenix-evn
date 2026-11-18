package app

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/content/contenthttp"
	"golang-core/backend/internal/modules/identity/identityhttp"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

// Pinger is the database capability needed by readiness.
type Pinger interface{ Ping(context.Context) error }

// Registrar mounts a module's routes on the /api/v1 group.
type Registrar interface{ Register(*gin.RouterGroup) }

const publicContentsPath = "/api/v1/public/contents"

// publicNoStore marks the two public content paths uncacheable. It is global
// because Gin runs only global middleware for 405 responses, which a route
// group middleware would miss. It touches no other path.
func publicNoStore(c *gin.Context) {
	path := c.Request.URL.Path
	if path == publicContentsPath || strings.HasPrefix(path, publicContentsPath+"/") {
		c.Header("Cache-Control", "no-store")
	}
	c.Next()
}

// NewRouter registers health, identity and content routes. Further modules
// pass as registrars; a nil registrar is skipped.
func NewRouter(logger *slog.Logger, db Pinger, healthTimeout time.Duration, auth *identityhttp.Handler, contents *contenthttp.Handler, registrars ...Registrar) *gin.Engine {
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(httpapi.Middleware(logger))
	if auth != nil {
		router.Use(auth.NoStore)
	}
	router.Use(publicNoStore)
	router.NoRoute(func(c *gin.Context) { httpapi.Fail(c, apperror.New(apperror.NotFound, "", nil)) })
	router.NoMethod(httpapi.MethodNotAllowed)
	router.SetTrustedProxies(nil)

	api := router.Group("/api/v1")
	api.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})

	api.GET("/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), healthTimeout)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not ready"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})
	if auth != nil {
		auth.Register(api)
	}
	if contents != nil {
		contents.Register(api)
	}
	for _, registrar := range registrars {
		if registrar != nil {
			registrar.Register(api)
		}
	}
	return router
}
