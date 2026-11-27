package http

import "github.com/gin-gonic/gin"

type RouteHandlers struct {
	CSRF            *CSRFHandler
	Login           *LoginHandler
	MFA             *MFAHandler
	MFAConfirmation *MFAConfirmationHandler
	MFAEnrollment   *MFAEnrollmentHandler
	Recovery        *RecoveryHandler
	Registration    *RegistrationHandler
	Verification    *VerificationHandler
	Session         *SessionHandler
	SessionQuery    *SessionQueryHandler
}

func RegisterRoutes(
	router *gin.RouterGroup,
	handlers RouteHandlers,
	rateLimits RateLimits,
) {
	router.GET("/auth/csrf", handlers.CSRF.GetToken)
	router.POST("/auth/login", rateLimits.Login, handlers.Login.Login)
	router.POST("/auth/logout", handlers.Session.Logout)
	router.POST(
		"/auth/mfa/enrollment",
		rateLimits.MFA,
		handlers.MFAEnrollment.Enroll,
	)
	router.POST(
		"/auth/mfa/enrollment/:enrollment_id/confirmation",
		rateLimits.MFA,
		handlers.MFAConfirmation.Confirm,
	)
	router.GET("/auth/mfa/challenge", handlers.MFA.Challenge)
	router.POST("/auth/mfa/verify", rateLimits.MFA, handlers.MFA.Verify)
	router.POST(
		"/auth/password/recovery",
		rateLimits.Recovery,
		handlers.Recovery.Request,
	)
	router.POST(
		"/auth/password/reset",
		rateLimits.Recovery,
		handlers.Recovery.Reset,
	)
	if handlers.Registration != nil {
		router.POST("/auth/register", rateLimits.Recovery, handlers.Registration.Register)
	}
	if handlers.Verification != nil {
		router.POST("/auth/activation", rateLimits.Recovery, handlers.Verification.Activate)
		if handlers.Verification.resender != nil {
			router.POST("/auth/verification/resend", rateLimits.Recovery, handlers.Verification.Resend)
		}
	}
	router.GET("/auth/session", handlers.SessionQuery.Current)
	router.GET("/auth/sessions", handlers.SessionQuery.List)
	router.DELETE("/auth/sessions/:session_id", handlers.SessionQuery.Revoke)
}

func RegisterCSRFRoutes(router *gin.RouterGroup, handler *CSRFHandler) {
	router.GET("/auth/csrf", handler.GetToken)
}
