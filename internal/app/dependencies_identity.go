package app

import (
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	identitygorm "github.com/korwlik23/go-api-starter/internal/modules/identity/adapters/gorm"
	identityapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application"
	authapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/auth"
	identityhttp "github.com/korwlik23/go-api-starter/internal/modules/identity/transport/http"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/mail"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/telemetry"
	gormdb "gorm.io/gorm"
)

// Identity runtime: wires repositories, security, use cases and HTTP handlers of the identity module.
const (
	mfaPendingIdleTTL     = 5 * time.Minute
	mfaPendingAbsoluteTTL = 10 * time.Minute
	mfaEnrollmentTTL      = 10 * time.Minute
	passwordRecoveryTTL   = 30 * time.Minute
	userActivationTTL     = 24 * time.Hour
)

type identityTransactionManager interface {
	database.Transactor
	database.ConnectionProvider
}

type identityRuntime struct {
	handlers           identityhttp.RouteHandlers
	mailSender         mail.Sender
	profile            *identityhttp.ProfileHandler
	password           *identityhttp.PasswordHandler
	adminUserLifecycle *identityhttp.AdminUserLifecycleHandler
	rateLimits         identityhttp.RateLimits
	authenticate       gin.HandlerFunc
	csrf               gin.HandlerFunc
	// csrfAllowingBearer replaces csrf when the api_keys module is enabled.
	csrfAllowingBearer gin.HandlerFunc
	cookieName         string
	// What an optional way of signing in needs to end in a normal session.
	signIn      *authapp.LoginFlow
	users       *identitygorm.UserRepository
	writeCookie identityhttp.SessionCookieWriter
}

func buildIdentityRuntime(
	db *gormdb.DB,
	cfg config.Config,
	trustedProxies config.TrustedProxySet,
	limiting rateLimiting,
	sessions sessionStorage,
	metrics *telemetry.Metrics,
	logger *slog.Logger,
	mailSender mail.Sender,
	authorization authorizationRuntime,
) (identityRuntime, error) {
	transactions := authorization.transactions
	repositories, err := newIdentityRepositories(db, transactions, sessions)
	if err != nil {
		return identityRuntime{}, err
	}
	security, err := newIdentitySecurity(cfg)
	if err != nil {
		return identityRuntime{}, err
	}
	useCases, err := newIdentityUseCases(cfg, repositories, security, transactions, mailSender, logger, metrics)
	if err != nil {
		return identityRuntime{}, err
	}
	cookie, err := identityhttp.NewSessionCookie(identityhttp.SessionCookieConfig{
		Name:       cfg.Session.CookieName,
		Production: strings.EqualFold(string(cfg.App.Environment), "production"),
		Secure:     cfg.Session.CookieSecure,
	})
	if err != nil {
		return identityRuntime{}, err
	}
	handlers, err := newIdentityHandlers(
		useCases,
		repositories,
		cookie,
		trustedProxies,
		metrics,
	)
	if err != nil {
		return identityRuntime{}, err
	}
	profileService, err := identityapp.NewProfileService(repositories.profiles, nil)
	if err != nil {
		return identityRuntime{}, err
	}
	profileHandler, err := identityhttp.NewProfileHandler(profileService)
	if err != nil {
		return identityRuntime{}, err
	}
	passwordService, err := identityapp.NewChangePasswordService(identityapp.ChangePasswordDependencies{
		Passwords: repositories.passwords,
		Writer:    repositories.passwords,
		Verifier:  security.passwords,
		Hasher:    security.passwords,
		Now:       time.Now,
	})
	if err != nil {
		return identityRuntime{}, err
	}
	passwordHandler, err := identityhttp.NewPasswordHandler(passwordService, cookie.Clear)
	if err != nil {
		return identityRuntime{}, err
	}
	adminUserQuery, err := identitygorm.NewAdminUserQueryRepository(db)
	if err != nil {
		return identityRuntime{}, err
	}
	adminUserCommands, err := identitygorm.NewTransactionalAdminUserCommandRepository(
		transactions, db.Dialector.Name(), sessions.bind,
	)
	if err != nil {
		return identityRuntime{}, err
	}
	adminPasswordResetFactory, err := authapp.NewAdminPasswordResetFactory(authapp.PasswordResetFactoryDependencies{
		Tokens: security.recoveryTokens, Delivery: security.recoveryDelivery,
		NewID: newRuntimeID, Now: time.Now, TTL: passwordRecoveryTTL,
	})
	if err != nil {
		return identityRuntime{}, err
	}
	adminUserLifecycleService, err := identityapp.NewAdminUserLifecycleService(identityapp.AdminUserLifecycleDependencies{
		Transactions: transactions, Authorizer: authorization.systemAuthorizer,
		Query: adminUserQuery, Registration: repositories.registration,
		Commands:    adminUserCommands,
		Auditor:     authorizationAuditAdapter{appender: authorization.auditor},
		Activations: useCases.activationFactory, PasswordResets: adminPasswordResetFactory,
		Sender: mailSender, NewID: newRuntimeID, Now: time.Now,
		Origin: cfg.Origins.Admin.String(), Logger: logger,
	})
	if err != nil {
		return identityRuntime{}, err
	}
	adminUserLifecycle, err := identityhttp.NewAdminUserLifecycleHandler(adminUserLifecycleService)
	if err != nil {
		return identityRuntime{}, err
	}
	authenticate, err := platformmiddleware.NewSessionAuthentication(
		platformmiddleware.SessionAuthenticationConfig{
			CookieName:            cookie.Name(),
			Sessions:              repositories.sessions,
			AuthorizationVersions: repositories.users,
			SessionTokens:         security.sessionTokens,
			Now:                   time.Now,
		},
	)
	if err != nil {
		return identityRuntime{}, err
	}
	csrfConfig := platformmiddleware.CSRFConfig{
		TrustedOrigin: cfg.Origins.Admin.String(),
		CookieName:    cookie.Name(),
		Sessions:      repositories.sessions,
		SessionTokens: security.sessionTokens,
		CSRFTokens:    security.csrfTokens,
		Now:           time.Now,
	}
	csrf, err := platformmiddleware.NewCSRF(csrfConfig)
	if err != nil {
		return identityRuntime{}, err
	}
	csrfConfig.AllowBearerWithoutSessionCookie = true
	csrfAllowingBearer, err := platformmiddleware.NewCSRF(csrfConfig)
	if err != nil {
		return identityRuntime{}, err
	}
	rateLimits, err := identityhttp.NewRateLimits(identityhttp.RateLimitDependencies{
		Limiter: metrics.RateLimits(limiting.limiter), TrustedProxies: trustedProxies,
		ClientKey: limiting.clientKey, Logger: logger,
	})
	if err != nil {
		return identityRuntime{}, err
	}
	return identityRuntime{
		handlers: handlers, mailSender: mailSender, profile: profileHandler, password: passwordHandler,
		adminUserLifecycle: adminUserLifecycle, rateLimits: rateLimits,
		authenticate: authenticate, csrf: csrf,
		csrfAllowingBearer: csrfAllowingBearer, cookieName: cookie.Name(),
		signIn: useCases.login, users: repositories.users, writeCookie: cookie.Write,
	}, nil
}
