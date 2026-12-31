package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"
	operationsgorm "github.com/korwlik23/go-api-starter/internal/modules/operations/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/platform/apidocs"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/korwlik23/go-api-starter/internal/platform/httpserver"
	"github.com/korwlik23/go-api-starter/internal/platform/jobs"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/telemetry"
)

func buildPublicRuntime(
	ctx context.Context,
	cfg config.Config,
) (HTTPServer, func() error, error) {
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		return nil, nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, nil, database.ErrUnavailable
	}
	closeDependencies := sqlDB.Close
	fail := func(cause error) (HTTPServer, func() error, error) {
		_ = closeDependencies()
		return nil, nil, cause
	}
	moduleRegistry, err := Modules()
	if err != nil {
		return fail(err)
	}
	moduleRepository, err := operationsgorm.NewModuleStateRepository(
		db,
		cfg.Database.MigrationLockTimeout,
	)
	if err != nil {
		return fail(err)
	}
	enabledModules, err := enabledModuleConfiguration(moduleRegistry, cfg.Modules.Enabled)
	if err != nil {
		return fail(err)
	}
	moduleProbe, err := newModuleProjectionProbe(
		moduleRegistry,
		enabledModules,
		moduleRepository,
	)
	if err != nil {
		return fail(err)
	}
	if err := moduleProbe(ctx); err != nil {
		return fail(err)
	}
	level := slog.LevelInfo
	if err := level.UnmarshalText([]byte(cfg.Log.Level)); err != nil {
		return fail(fmt.Errorf("app: invalid log level"))
	}
	logger := telemetry.NewLogger(os.Stdout, telemetry.LoggerOptions{
		Service: cfg.App.Name, Environment: string(cfg.App.Environment), Level: level,
	})
	redisClient, err := buildRedisClient(ctx, cfg.Redis, cfg.App.Name, logger)
	if err != nil {
		return fail(err)
	}
	if redisClient != nil {
		closeDependencies = closeAll(redisClient.Close, sqlDB.Close)
	}
	sessions, err := buildSessionStorage(cfg.Session, db, redisClient)
	if err != nil {
		return fail(err)
	}
	authorization, err := buildAuthorizationRuntime(db, moduleRepository, sessions)
	if err != nil {
		return fail(err)
	}
	localization, err := buildLocalizationRuntime(
		db,
		authorization.systemAuthorizer,
		authorization.transactions,
		authorization.auditor,
	)
	if err != nil {
		return fail(err)
	}
	settings, err := buildSettingsRuntime(authorization)
	if err != nil {
		return fail(err)
	}
	notifications, err := buildNotificationsRuntime(authorization)
	if err != nil {
		return fail(err)
	}
	operationsJobs, err := buildOperationsJobsRuntime(authorization)
	if err != nil {
		return fail(err)
	}
	metrics := telemetry.NewMetrics()
	if err := watchStorage(metrics, sqlDB, authorization.transactions); err != nil {
		return fail(err)
	}
	cacheStore, err := buildCacheStore(cfg.Cache, redisClient, logger, metrics)
	if err != nil {
		return fail(err)
	}
	eventOutbox, err := buildEventOutbox(authorization.transactions)
	if err != nil {
		return fail(err)
	}
	cms, err := buildCMSRuntime(db, cfg, authorization, cacheStore, eventOutbox.publisher)
	if err != nil {
		return fail(err)
	}

	trustedProxies, err := config.ParseTrustedProxyCIDRs(cfg.HTTP.TrustedProxyCIDRs)
	if err != nil {
		return fail(err)
	}
	corsOrigins := make([]string, len(cfg.HTTP.CORSAllowedOrigins))
	for index := range cfg.HTTP.CORSAllowedOrigins {
		corsOrigins[index] = cfg.HTTP.CORSAllowedOrigins[index].String()
	}
	cors, err := platformmiddleware.NewCORS(corsOrigins)
	if err != nil {
		return fail(err)
	}
	rateLimits, err := buildRateLimiting(cfg, redisClient, logger)
	if err != nil {
		return fail(err)
	}
	mailSender, err := buildMailSender(cfg.Mail)
	if err != nil {
		return fail(err)
	}
	identity, err := buildIdentityRuntime(
		db,
		cfg,
		trustedProxies,
		rateLimits,
		sessions,
		metrics,
		logger,
		mailSender,
		authorization,
	)
	if err != nil {
		return fail(err)
	}
	var apiKeys apiKeysRuntime
	if enabledModules["api_keys"] {
		apiKeys, err = buildAPIKeysRuntime(db, cfg, authorization, logger)
		if err != nil {
			return fail(err)
		}
		identity, err = withAPIKeyAuthentication(identity, apiKeys, identity.cookieName, logger)
		if err != nil {
			return fail(err)
		}
	}
	limitTo := func(policy string) gin.HandlerFunc {
		return platformmiddleware.RateLimit(platformmiddleware.RateLimitOptions{
			Policy: policy, Limiter: metrics.RateLimits(rateLimits.limiter),
			TrustedProxies: trustedProxies, ClientKey: rateLimits.clientKey, Logger: logger,
		})
	}
	var accessTokens jwtRuntime
	if enabledModules["jwt"] {
		accessTokens, err = buildJWTRuntime(db, cfg, authorization, identity, limitTo(accessTokenPolicy))
		if err != nil {
			return fail(err)
		}
		identity, err = withAccessTokens(identity, accessTokens, logger)
		if err != nil {
			return fail(err)
		}
	}
	var featureFlags featureFlagsRuntime
	if enabledModules["feature_flags"] {
		featureFlags, err = buildFeatureFlagsRuntime(authorization)
		if err != nil {
			return fail(err)
		}
	}
	var webhooks webhooksRuntime
	var subscribers []events.Subscriber
	if enabledModules["webhooks"] {
		webhooks, err = buildWebhooksRuntime(cfg, authorization, limitTo(webhookTestPolicy))
		if err != nil {
			return fail(err)
		}
		subscribers = append(subscribers, webhooks.subscriber)
	}
	var search searchRuntime
	if enabledModules["search"] {
		search, err = buildSearchRuntime(db, cfg, authorization, cms.guards.pagesRead, limitTo(publicSearchPolicy))
		if err != nil {
			return fail(err)
		}
		subscribers = append(subscribers, search.subscriber)
	}

	var importExport importExportRuntime
	if enabledModules["import_export"] {
		importExport, err = buildImportExportRuntime(cfg, authorization, cms.transferable, settings.service, localization.reader)
		if err != nil {
			return fail(err)
		}
	}

	var analytics analyticsRuntime
	if enabledModules["analytics"] {
		analytics, err = buildAnalyticsRuntime(db, cfg, authorization, limitTo(pageViewPolicy))
		if err != nil {
			return fail(err)
		}
	}

	var oidc oidcRuntime
	if enabledModules["oidc"] {
		oidc, err = buildOIDCRuntime(cfg, authorization, identity, metrics, logger)
		if err != nil {
			return fail(err)
		}
	}

	readinessProbes := []httpserver.Probe{
		{Name: "database", Critical: true, Check: sqlDB.PingContext},
		{Name: "module_projection", Critical: true, Check: moduleProbe},
	}
	if cms.mediaReadiness != nil {
		readinessProbes = append(readinessProbes, httpserver.Probe{
			Name: "media_storage", Critical: true,
			Check: cms.mediaReadiness,
		})
	}
	if redisClient != nil {
		// Nobody can sign in while a Redis session store is down. The cache and
		// rate limits keep working without Redis, so they do not stop traffic.
		sessionsNeedRedis := cfg.Session.Store == redisSessionStore
		readinessProbes = append(readinessProbes, redisProbe(redisClient, sessionsNeedRedis))
	}
	readiness := httpserver.NewReadinessGate(httpserver.Readiness{
		Timeout: cfg.Database.ConnectTimeout,
		Probes:  readinessProbes,
	})
	moduleRouteGate, err := newModuleRouteGate(moduleRegistry, enabledModules)
	if err != nil {
		return fail(err)
	}
	router := httpserver.NewRouter(readiness)
	if trustedProxies.Enabled() {
		if err := router.SetTrustedProxies(trustedProxies.Strings()); err != nil {
			return fail(fmt.Errorf("app: invalid trusted proxy configuration"))
		}
	}
	router.Use(
		metrics.HTTP(),
		platformmiddleware.SecurityHeaders(),
		platformmiddleware.RequestID(nil),
		cors,
		identity.rateLimits.Baseline,
		moduleRouteGate,
	)
	apidocs.Register(router, apiDocuments(cfg.Docs))
	RegisterPublicSystemRoutes(
		router.Group("/api/v1"),
		localization.locales,
		localization.catalog,
		settings.publicHandler,
	)
	RegisterIdentityRoutes(router.Group("/api/v1"), identity)
	RegisterAuthorizationRoutes(router.Group("/api/v1"), authorization, identity)
	RegisterAdministrationRoutes(router.Group("/api/v1"), authorization, identity)
	RegisterIdentityProfileRoutes(router.Group("/api/v1"), identity, authorization)
	RegisterSettingsRoutes(router.Group("/api/v1"), settings, identity)
	RegisterNotificationsRoutes(router.Group("/api/v1"), notifications, identity)
	RegisterOperationsJobRoutes(router.Group("/api/v1"), operationsJobs, identity)
	RegisterCMSRoutes(router.Group("/api/v1"), cms, identity)
	RegisterAPIKeyRoutes(router.Group("/api/v1"), apiKeys, identity)
	RegisterFeatureFlagRoutes(router.Group("/api/v1"), featureFlags, identity)
	RegisterWebhookRoutes(router.Group("/api/v1"), webhooks, identity)
	RegisterSearchRoutes(router.Group("/api/v1"), search, identity)
	RegisterImportExportRoutes(router.Group("/api/v1"), importExport, identity)
	RegisterAnalyticsRoutes(router.Group("/api/v1"), analytics, identity)
	RegisterJWTRoutes(router.Group("/api/v1"), accessTokens, identity)
	RegisterOIDCRoutes(router.Group("/api/v1"), oidc, identity)
	protectedSystem := router.Group("/api/v1")
	protectedSystem.Use(identity.authenticate, identity.csrf)
	RegisterProtectedSystemRoutes(
		protectedSystem,
		localization.management,
		localization.catalog,
		localization.preferences,
		localization.importExport,
	)
	dispatch, err := eventOutbox.dispatcher(subscribers...)
	if err != nil {
		return fail(err)
	}
	var server HTTPServer = httpserver.NewServer(httpserver.ServerConfig{
		Address: cfg.HTTP.Address, ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		ShutdownTimeout: cfg.HTTP.ShutdownTimeout,
	}, router, readiness)
	server, err = withBackgroundJobs(server, logger, dispatch, cms.scheduleJob)
	if err != nil {
		return fail(err)
	}
	// Their own loops: slow receivers or a large index must not delay scheduled
	// publishing.
	for _, job := range []jobs.Job{webhooks.job, search.job, importExport.job, analytics.job} {
		if job == nil {
			continue
		}
		server, err = withBackgroundJobs(server, logger, job)
		if err != nil {
			return fail(err)
		}
	}
	if cfg.Metrics.Listen == "" {
		return server, closeDependencies, nil
	}
	return httpserver.WithMetrics(server, cfg.Metrics.Listen, metrics.Handler()), closeDependencies, nil
}
