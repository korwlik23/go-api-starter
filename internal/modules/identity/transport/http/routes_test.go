package http

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRegisterRoutesExposesTheIdentityContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	routes := router.Group("/api/v1")
	routes.Use(func(ctx *gin.Context) { ctx.Next() })

	RegisterRoutes(routes, RouteHandlers{
		CSRF:            &CSRFHandler{},
		Login:           &LoginHandler{},
		MFA:             &MFAHandler{},
		MFAConfirmation: &MFAConfirmationHandler{},
		MFAEnrollment:   &MFAEnrollmentHandler{},
		Recovery:        &RecoveryHandler{},
		Session:         &SessionHandler{},
		SessionQuery:    &SessionQueryHandler{},
	}, RateLimits{
		Login:    func(ctx *gin.Context) { ctx.Next() },
		Recovery: func(ctx *gin.Context) { ctx.Next() },
		MFA:      func(ctx *gin.Context) { ctx.Next() },
	})

	got := make([]string, 0, len(router.Routes()))
	for _, route := range router.Routes() {
		got = append(got, route.Method+" "+route.Path)
	}
	want := []string{
		"DELETE /api/v1/auth/sessions/:session_id",
		"GET /api/v1/auth/csrf",
		"GET /api/v1/auth/mfa/challenge",
		"GET /api/v1/auth/session",
		"GET /api/v1/auth/sessions",
		"POST /api/v1/auth/login",
		"POST /api/v1/auth/logout",
		"POST /api/v1/auth/mfa/enrollment",
		"POST /api/v1/auth/mfa/enrollment/:enrollment_id/confirmation",
		"POST /api/v1/auth/mfa/verify",
		"POST /api/v1/auth/password/recovery",
		"POST /api/v1/auth/password/reset",
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("registered routes = %#v, want %#v", got, want)
	}
}

func TestRegisterRoutesExposesRegistrationRoutesOnlyWhenEnabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	noOp := func(ctx *gin.Context) { ctx.Next() }
	registration, err := NewRegistrationHandler(&registrationExecutorStub{})
	if err != nil {
		t.Fatal(err)
	}
	verification, err := NewVerificationHandler(&resendExecutorStub{}, &activationExecutorStub{})
	if err != nil {
		t.Fatal(err)
	}
	RegisterRoutes(router.Group("/api/v1"), RouteHandlers{
		CSRF: &CSRFHandler{}, Login: &LoginHandler{}, MFA: &MFAHandler{},
		MFAConfirmation: &MFAConfirmationHandler{}, MFAEnrollment: &MFAEnrollmentHandler{},
		Recovery: &RecoveryHandler{}, Registration: registration, Verification: verification,
		Session: &SessionHandler{}, SessionQuery: &SessionQueryHandler{},
	}, RateLimits{Login: noOp, Recovery: noOp, MFA: noOp})

	got := make([]string, 0, len(router.Routes()))
	for _, route := range router.Routes() {
		got = append(got, route.Method+" "+route.Path)
	}
	require.Contains(t, got, "POST /api/v1/auth/register")
	require.Contains(t, got, "POST /api/v1/auth/verification/resend")
	require.Contains(t, got, "POST /api/v1/auth/activation")
}

func TestRegistrationRoutesUseRecoveryRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	registrar := &registrationExecutorStub{}
	registration, err := NewRegistrationHandler(registrar)
	require.NoError(t, err)
	verification, err := NewVerificationHandler(&resendExecutorStub{}, &activationExecutorStub{})
	require.NoError(t, err)
	noOp := func(ctx *gin.Context) { ctx.Next() }
	rateLimited := func(ctx *gin.Context) { ctx.AbortWithStatus(http.StatusTooManyRequests) }
	RegisterRoutes(router.Group("/api/v1"), RouteHandlers{
		CSRF: &CSRFHandler{}, Login: &LoginHandler{}, MFA: &MFAHandler{},
		MFAConfirmation: &MFAConfirmationHandler{}, MFAEnrollment: &MFAEnrollmentHandler{},
		Recovery: &RecoveryHandler{}, Registration: registration, Verification: verification,
		Session: &SessionHandler{}, SessionQuery: &SessionQueryHandler{},
	}, RateLimits{Login: noOp, Recovery: rateLimited, MFA: noOp})
	for _, path := range []string{"/auth/register", "/auth/verification/resend", "/auth/activation"} {
		request := httptest.NewRequest(http.MethodPost, "/api/v1"+path, strings.NewReader(`{"email":"person@example.test"}`))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		require.Equal(t, http.StatusTooManyRequests, response.Code, path)
	}
	require.False(t, registrar.called)
}
