package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	authapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/auth"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/stretchr/testify/require"
)

func TestRegistrationAndVerificationHandlersRequireAnonymousSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	for _, testCase := range []struct {
		name       string
		state      identitydomain.SessionState
		cookie     bool
		wantStatus int
	}{
		{name: "missing session", wantStatus: http.StatusUnauthorized},
		{name: "anonymous session", state: identitydomain.SessionStateAnonymous, cookie: true, wantStatus: http.StatusAccepted},
		{name: "authenticated session", state: identitydomain.SessionStateAuthenticated, cookie: true, wantStatus: http.StatusForbidden},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			registrar := &registrationExecutorStub{}
			handler, err := NewRegistrationHandler(registrar)
			require.NoError(t, err)
			router, cookieName, cookieValue := registrationTestRouter(t, now, testCase.state, testCase.cookie)
			router.POST("/auth/register", handler.Register)
			request := httptest.NewRequest(http.MethodPost, "/auth/register", bytes.NewBufferString(`{"email":"person@example.test"}`))
			request.Header.Set("Content-Type", "application/json")
			if testCase.cookie {
				request.AddCookie(&http.Cookie{Name: cookieName, Value: cookieValue})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			require.Equal(t, testCase.wantStatus, response.Code)
			require.Equal(t, testCase.wantStatus == http.StatusAccepted, registrar.called)
			if response.Code == http.StatusAccepted {
				require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
				require.JSONEq(t, `{"status":"accepted"}`, response.Body.String())
			}
		})
	}
}

func TestVerificationHandlerActivatesWithoutReturningToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	activator := &activationExecutorStub{}
	resender := &resendExecutorStub{}
	handler, err := NewVerificationHandler(resender, activator)
	require.NoError(t, err)
	router, cookieName, cookieValue := registrationTestRouter(t, now, identitydomain.SessionStateAnonymous, true)
	router.POST("/auth/activation", handler.Activate)
	request := httptest.NewRequest(http.MethodPost, "/auth/activation", bytes.NewBufferString(`{"token":"activation-secret","new_password":"a long secure passphrase"}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: cookieName, Value: cookieValue})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	require.Equal(t, http.StatusNoContent, response.Code)
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	require.Equal(t, "no-referrer", response.Header().Get("Referrer-Policy"))
	require.NotContains(t, response.Body.String(), "activation-secret")
	require.Equal(t, "activation-secret", activator.command.RawToken)
	require.Equal(t, "a long secure passphrase", activator.command.NewPassword)
}

func TestVerificationHandlerReturnsGenericValidationForInvalidToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	activator := &activationExecutorStub{err: authapp.ErrActivationInvalid}
	handler, err := NewVerificationHandler(nil, activator)
	require.NoError(t, err)
	router, cookieName, cookieValue := registrationTestRouter(t, now, identitydomain.SessionStateAnonymous, true)
	router.POST("/auth/activation", handler.Activate)
	request := httptest.NewRequest(http.MethodPost, "/auth/activation", bytes.NewBufferString(`{"token":"expired-secret","new_password":"a long secure passphrase"}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: cookieName, Value: cookieValue})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	require.Equal(t, http.StatusUnprocessableEntity, response.Code)
	require.NotContains(t, response.Body.String(), "expired-secret")
}

func TestResendVerificationUsesGenericAcceptedResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	resender := &resendExecutorStub{}
	handler, err := NewVerificationHandler(resender, &activationExecutorStub{})
	require.NoError(t, err)
	router, cookieName, cookieValue := registrationTestRouter(t, now, identitydomain.SessionStateAnonymous, true)
	router.POST("/auth/verification/resend", handler.Resend)
	request := httptest.NewRequest(http.MethodPost, "/auth/verification/resend", bytes.NewBufferString(`{"email":"person@example.test"}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: cookieName, Value: cookieValue})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	require.Equal(t, http.StatusAccepted, response.Code)
	require.JSONEq(t, `{"status":"accepted"}`, response.Body.String())
	require.Equal(t, "person@example.test", resender.email)
}

type registrationExecutorStub struct {
	called  bool
	command authapp.RegisterCommand
	err     error
}

func (stub *registrationExecutorStub) Execute(_ context.Context, command authapp.RegisterCommand) error {
	stub.called = true
	stub.command = command
	return stub.err
}

type resendExecutorStub struct {
	email string
	err   error
}

func (stub *resendExecutorStub) Execute(_ context.Context, email string) error {
	stub.email = email
	return stub.err
}

type activationExecutorStub struct {
	command authapp.ActivateEmailCommand
	err     error
}

func (stub *activationExecutorStub) Execute(_ context.Context, command authapp.ActivateEmailCommand) error {
	stub.command = command
	return stub.err
}

type registrationSessionStoreStub struct{ session identitydomain.Session }

func (stub registrationSessionStoreStub) FindByTokenHash(context.Context, identitydomain.TokenHash) (identitydomain.Session, error) {
	return stub.session, nil
}

type registrationAuthorizationVersionStub struct{}

func (registrationAuthorizationVersionStub) CurrentAuthorizationVersion(context.Context, string) (int64, error) {
	return 1, nil
}

func registrationTestRouter(
	t *testing.T,
	now time.Time,
	state identitydomain.SessionState,
	withCookie bool,
) (*gin.Engine, string, string) {
	t.Helper()
	codec, err := platformcrypto.NewTokenCodec(bytes.Repeat([]byte{0x61}, 32), "identity.session.v1")
	require.NoError(t, err)
	version := int64(1)
	userID := "018f0000-0000-7000-8000-000000000001"
	session := identitydomain.Session{
		ID: "session-id", TokenHash: identitydomain.TokenHash(codec.Hash("anonymous-cookie")),
		State: state, IdleExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(2 * time.Hour),
	}
	if state != identitydomain.SessionStateAnonymous {
		session.UserID = &userID
		session.AuthorizationVersion = &version
	}
	authentication, err := platformmiddleware.NewSessionAuthentication(platformmiddleware.SessionAuthenticationConfig{
		CookieName: "session", Sessions: registrationSessionStoreStub{session: session},
		AuthorizationVersions: registrationAuthorizationVersionStub{}, SessionTokens: codec,
		Now: func() time.Time { return now },
	})
	require.NoError(t, err)
	router := gin.New()
	router.Use(authentication)
	return router, "session", "anonymous-cookie"
}
