package app

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"os"
	"time"

	operationsgorm "github.com/korwlik23/go-api-starter/internal/modules/operations/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/platform/apidocs"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/httpserver"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/ratelimit"
	"github.com/korwlik23/go-api-starter/internal/platform/telemetry"
)

const maximumRateLimitClients = 10_000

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
	authorization, err := buildAuthorizationRuntime(db, moduleRepository)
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
	cacheStore, err := buildCacheStore(cfg.Cache, redisClient, logger)
	if err != nil {
		return fail(err)
	}
	cms, err := buildCMSRuntime(db, cfg, authorization, cacheStore)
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
	limiter, err := ratelimit.NewLimiter(
		map[string]ratelimit.Policy{
			"baseline": {
				Capacity: cfg.RateLimits.Baseline.Capacity,
				Window:   cfg.RateLimits.Baseline.Window,
			},
			"login": {
				Capacity: cfg.RateLimits.Login.Capacity,
				Window:   cfg.RateLimits.Login.Window,
			},
			"recovery": {
				Capacity: cfg.RateLimits.Recovery.Capacity,
				Window:   cfg.RateLimits.Recovery.Window,
			},
			"mfa": {
				Capacity: cfg.RateLimits.MFA.Capacity,
				Window:   cfg.RateLimits.MFA.Window,
			},
		},
		ratelimit.Options{
			Clock:               time.Now,
			MaxEntriesPerPolicy: maximumRateLimitClients,
		},
	)
	if err != nil {
		return fail(err)
	}
	var clientKeySecret [32]byte
	if _, err := rand.Read(clientKeySecret[:]); err != nil {
		return fail(fmt.Errorf("app: client key entropy unavailable"))
	}
	clientKey, err := platformmiddleware.NewHMACClientKeyer(clientKeySecret[:])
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
		limiter,
		clientKey,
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
	var featureFlags featureFlagsRuntime
	if enabledModules["feature_flags"] {
		featureFlags, err = buildFeatureFlagsRuntime(authorization)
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
		// The cache degrades to misses, so an outage must not stop traffic.
		readinessProbes = append(readinessProbes, redisProbe(redisClient, false))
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
	protectedSystem := router.Group("/api/v1")
	protectedSystem.Use(identity.authenticate, identity.csrf)
	RegisterProtectedSystemRoutes(
		protectedSystem,
		localization.management,
		localization.catalog,
		localization.preferences,
		localization.importExport,
	)
	server := httpserver.NewServer(httpserver.ServerConfig{
		Address: cfg.HTTP.Address, ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		ShutdownTimeout: cfg.HTTP.ShutdownTimeout,
	}, router, readiness)
	return server, closeDependencies, nil
}
