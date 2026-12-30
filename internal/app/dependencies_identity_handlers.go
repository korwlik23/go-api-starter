package app

import (
	nethttp "net/http"
	"time"

	"github.com/gin-gonic/gin"
	identityhttp "github.com/korwlik23/go-api-starter/internal/modules/identity/transport/http"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/telemetry"
)

// Identity HTTP handlers: transport bindings for the identity use cases.
func newIdentityHandlers(
	useCases identityUseCases,
	repositories identityRepositories,
	cookie *identityhttp.SessionCookie,
	trustedProxies config.TrustedProxySet,
	metrics *telemetry.Metrics,
) (identityhttp.RouteHandlers, error) {
	csrfHandler, err := identityhttp.NewCSRFHandler(
		useCases.createAnonymous,
		useCases.reissueCSRF,
		func(ctx *gin.Context) (string, error) { return ctx.Cookie(cookie.Name()) },
		cookie.Write,
	)
	if err != nil {
		return identityhttp.RouteHandlers{}, err
	}
	loginHandler, err := identityhttp.NewLoginHandler(
		useCases.login,
		cookie.Write,
		func(request *nethttp.Request) (string, error) {
			return platformmiddleware.ResolveClientAddress(request, trustedProxies)
		},
	)
	if err != nil {
		return identityhttp.RouteHandlers{}, err
	}
	sessionHandler, err := identityhttp.NewSessionHandler(
		useCases.revoke,
		func(ctx *gin.Context) (string, error) {
			return ctx.Cookie(cookie.Name())
		},
		cookie.Clear,
	)
	if err != nil {
		return identityhttp.RouteHandlers{}, err
	}
	sessionQuery, err := identityhttp.NewSessionQueryHandler(
		repositories.users,
		repositories.sessions,
		time.Now,
	)
	if err != nil {
		return identityhttp.RouteHandlers{}, err
	}
	mfaEnrollment, err := identityhttp.NewMFAEnrollmentHandler(
		useCases.enrollMFA,
		repositories.users,
	)
	if err != nil {
		return identityhttp.RouteHandlers{}, err
	}
	mfaConfirmation, err := identityhttp.NewMFAConfirmationHandler(useCases.confirmMFA)
	if err != nil {
		return identityhttp.RouteHandlers{}, err
	}
	mfa := countedMFA{totp: useCases.verifyMFA, recovery: useCases.verifyRecovery, metrics: metrics}
	mfaHandler, err := identityhttp.NewMFAHandler(
		mfa,
		mfa,
		cookie.Write,
	)
	if err != nil {
		return identityhttp.RouteHandlers{}, err
	}
	recoveryHandler, err := identityhttp.NewRecoveryHandler(
		useCases.requestRecovery,
		useCases.resetPassword,
		cookie.Write,
	)
	if err != nil {
		return identityhttp.RouteHandlers{}, err
	}
	var registrationHandler *identityhttp.RegistrationHandler
	if useCases.registration != nil {
		registrationHandler, err = identityhttp.NewRegistrationHandler(useCases.registration)
		if err != nil {
			return identityhttp.RouteHandlers{}, err
		}
	}
	verificationHandler, err := identityhttp.NewVerificationHandler(
		useCases.resendVerification, useCases.emailActivation,
	)
	if err != nil {
		return identityhttp.RouteHandlers{}, err
	}
	return identityhttp.RouteHandlers{
		CSRF: csrfHandler, Login: loginHandler, MFA: mfaHandler,
		MFAConfirmation: mfaConfirmation, MFAEnrollment: mfaEnrollment,
		Recovery: recoveryHandler, Session: sessionHandler,
		SessionQuery: sessionQuery, Registration: registrationHandler,
		Verification: verificationHandler,
	}, nil
}
