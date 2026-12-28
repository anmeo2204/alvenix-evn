package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/app"
	"golang-core/backend/internal/app/wiring"
	"golang-core/backend/internal/config"
	"golang-core/backend/internal/modules/calendar"
	"golang-core/backend/internal/modules/calendar/calendarhttp"
	calendarpg "golang-core/backend/internal/modules/calendar/postgres"
	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/content/contenthttp"
	contentpg "golang-core/backend/internal/modules/content/postgres"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/identity/administrationhttp"
	"golang-core/backend/internal/modules/identity/identityhttp"
	identitypg "golang-core/backend/internal/modules/identity/postgres"
	"golang-core/backend/internal/modules/media"
	"golang-core/backend/internal/modules/media/local"
	"golang-core/backend/internal/modules/media/mediahttp"
	mediapg "golang-core/backend/internal/modules/media/postgres"
	"golang-core/backend/internal/modules/media/s3store"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/modules/rbac/management"
	rbacpg "golang-core/backend/internal/modules/rbac/postgres"
	"golang-core/backend/internal/modules/rbac/rbachttp"
	"golang-core/backend/internal/modules/roster"
	rostpg "golang-core/backend/internal/modules/roster/postgres"
	"golang-core/backend/internal/modules/roster/rosterhttp"
	"golang-core/backend/internal/modules/rosterreport"
	"golang-core/backend/internal/modules/rosterreport/rosterreporthttp"
	"golang-core/backend/internal/modules/staff"
	staffpg "golang-core/backend/internal/modules/staff/postgres"
	"golang-core/backend/internal/modules/staff/staffhttp"
	"golang-core/backend/internal/modules/taxonomy"
	taxonomypg "golang-core/backend/internal/modules/taxonomy/postgres"
	"golang-core/backend/internal/modules/taxonomy/taxonomyhttp"
	"golang-core/backend/internal/platform/database"
)

// run returns after its deferred cleanup; main applies the resulting exit code.
func main() { os.Exit(run()) }

func run() int {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		return 1
	}
	mediaCfg, err := config.LoadMedia()
	if err != nil {
		slog.Error("invalid storage configuration", "error", err)
		return 1
	}
	localStore, err := local.New(mediaCfg.LocalRoot)
	if err != nil {
		slog.Error("local storage startup failed")
		return 1
	}
	defer localStore.Close()
	stores := media.Registry{"local": localStore}
	if mediaCfg.S3Enabled {
		stores["s3"] = s3store.New(mediaCfg.S3Endpoint, mediaCfg.S3Region, mediaCfg.S3Bucket, mediaCfg.S3AccessKey, mediaCfg.S3SecretKey)
	}
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	var handler slog.Handler = slog.NewTextHandler(os.Stderr, opts)
	if cfg.AppEnv == "production" {
		handler = slog.NewJSONHandler(os.Stderr, opts)
	}
	logger := slog.New(handler)
	slog.SetDefault(logger)
	// Use our structured access/recovery logs in every environment.
	gin.SetMode(gin.ReleaseMode)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := database.Open(ctx, cfg)
	if err != nil {
		logger.Error("database startup failed", "error", err)
		return 1
	}
	// Every path after starting HTTP stops/closes it before this pool cleanup.
	defer pool.Close()
	logger.Info("database pool ready")
	identityRepo, mediaRepo, taxonomyRepo := identitypg.New(pool), mediapg.New(pool), taxonomypg.New(pool)
	identityService := identity.NewService(identityRepo, cfg.SessionTTL)
	contentRepo := contentpg.New(pool)
	contentService := content.NewService(contentRepo)
	publicContentAPI := contenthttp.NewPublic(content.NewPublicService(contentRepo))
	rbacRepo := rbacpg.New(pool)
	authz := rbac.NewAuthorizationService(rbacRepo)
	auth := identityhttp.New(identityService, cfg.AppOrigin, cfg.SessionCookieSecure, authz)
	calendarRepo := calendarpg.New(pool)
	calendarAPI := calendarhttp.New(calendar.NewService(calendarRepo), auth.Auth(), auth.CSRF(), authz)
	calendarService := calendar.NewService(calendarRepo)
	encoder, err := media.NewCWebPEncoder()
	if err != nil {
		logger.Error("cwebp executable unavailable")
		return 1
	}
	mediaService, err := media.NewService(mediaRepo, stores, mediaCfg.Default, mediaCfg.SpoolRoot)
	if err != nil {
		logger.Error("media startup failed")
		return 1
	}
	defer mediaService.Close()
	mediaAPI := mediahttp.New(mediaService, auth.Auth(), auth.CSRF(), authz).WithLibrary(media.NewLibrary(mediaRepo, stores))
	contentAPI := contenthttp.New(contentService, auth.Auth(), auth.CSRF(), authz)
	staffRepo := staffpg.New(pool)
	staffAPI := staffhttp.New(staff.NewService(staffRepo), auth.Auth(), auth.CSRF(), authz)
	staffService := staff.NewService(staffRepo)
	rosterService := roster.NewService(rostpg.New(pool), wiring.NewRosterStaffAdapter(staffService), wiring.NewRosterCalendarAdapter(calendarService))
	rosterAPI := rosterhttp.New(rosterService, auth.Auth(), auth.CSRF(), authz)
	reportAPI := rosterreporthttp.New(rosterreport.NewService(wiring.NewRosterReportReader(rosterService), wiring.NewRosterReportStaff(staffService), wiring.NewRosterReportCalendar(calendarService)), auth.Auth(), authz)
	usersAPI := administrationhttp.New(identity.NewAdministrationService(identityRepo), auth.Auth(), auth.CSRF(), authz)
	rbacAPI := rbachttp.NewManagementHandler(management.NewService(rbacRepo), auth.Auth(), auth.CSRF(), authz)
	categoryAPI := taxonomyhttp.NewCategoryHandler(taxonomy.NewCategoryService(taxonomyRepo), auth.Auth(), auth.CSRF(), authz)
	tagAPI := taxonomyhttp.NewTagHandler(taxonomy.NewTagService(taxonomyRepo), auth.Auth(), auth.CSRF(), authz)
	contentLinkAPI := taxonomyhttp.NewContentLinkHandler(taxonomy.NewContentLinkService(taxonomyRepo), auth.Auth(), auth.CSRF(), authz)
	routerOpts := app.Options{TrustedProxies: cfg.TrustedProxies, PublicRateLimit: cfg.PublicRateLimit}
	server := &http.Server{
		Addr: cfg.HTTPAddr, Handler: app.NewRouterWithOptions(routerOpts, logger, pool, cfg.DBHealthTimeout, auth, contentAPI, staffAPI, rbacAPI, calendarAPI, usersAPI, categoryAPI, tagAPI, contentLinkAPI, publicContentAPI, mediaAPI, rosterAPI, reportAPI),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
		ErrorLog: slog.NewLogLogger(handler, slog.LevelError),
	}
	listener, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		logger.Error("HTTP startup failed", "error", err)
		return 1
	}
	defer listener.Close()
	// Workers start only after startup can no longer fail. Every path below
	// reaches shutdown, which stops them before the deferred pool.Close.
	publisher := content.NewScheduledPublisher(contentRepo, content.DefaultPublishInterval, logger)
	publisher.Start()
	workers := []backgroundWorker{
		{"scheduled publisher", publisher},
		{"image worker", media.NewImageWorker(mediaRepo, stores, encoder)},
	}
	if cfg.SessionCleanupInterval > 0 {
		cleaner := identity.NewSessionCleaner(identityService, cfg.SessionCleanupInterval, logger)
		cleaner.Start()
		workers = append(workers, backgroundWorker{"session cleaner", cleaner})
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	logger.Info("HTTP server started", "addr", listener.Addr().String(), "env", cfg.AppEnv)
	failed := false
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server failed", "error", err)
			failed = true
			if closeErr := server.Close(); closeErr != nil {
				logger.Error("HTTP close failed", "error", closeErr)
			}
		}
	case <-ctx.Done():
	}
	stop()
	logger.Info("HTTP shutdown started")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	code := shutdown(shutdownCtx, server, logger, workers...)
	if failed {
		code = 1
	}
	return code
}
