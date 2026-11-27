package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	identityapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/stretchr/testify/require"
)

func TestAdminUserLifecycleHandlerCreateReturnsInvitationSummary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	service := &adminUserLifecycleServiceStub{detail: validAdminLifecycleDetail(now)}
	handler := mustAdminUserLifecycleHandler(t, service)
	response := serveAuthenticatedAdminLifecycleRequest(t, handler.Create, http.MethodPost, "/users", `{"email":"person@example.test","display_name":"Person","timezone":"UTC","preferred_locale":"en"}`)

	require.Equal(t, http.StatusCreated, response.Code)
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	require.Equal(t, "018f1f64-7b2a-7c10-8bf2-3c40d5f67585", service.createCommand.ActorUserID)
	require.Equal(t, "person@example.test", service.createCommand.Email)
	require.Contains(t, response.Body.String(), `"email_verified":true`)
}

func TestAdminUserLifecycleHandlerMapsCreateConflictForbiddenAndInvalid(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := `{"email":"person@example.test","display_name":"Person","timezone":"UTC","preferred_locale":"en"}`
	for _, test := range []struct {
		name string
		err  error
		want int
	}{
		{name: "duplicate email", err: identityapp.ErrAdminUserEmailConflict, want: http.StatusConflict},
		{name: "forbidden", err: identityapp.ErrAdminUserLifecycleDenied, want: http.StatusForbidden},
		{name: "invalid details", err: identityapp.ErrInvalidAdminUserLifecycleCommand, want: http.StatusUnprocessableEntity},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &adminUserLifecycleServiceStub{createErr: test.err}
			handler := mustAdminUserLifecycleHandler(t, service)
			response := serveAuthenticatedAdminLifecycleRequest(t, handler.Create, http.MethodPost, "/users", body)
			require.Equal(t, test.want, response.Code)
		})
	}
}

func TestAdminUserLifecycleHandlerUpdateMapsNotFoundAndVersionConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := `{"status":"active","expected_version":1,"expected_profile_version":1,"display_name":"Person","timezone":"UTC","preferred_locale":"en"}`
	for _, test := range []struct {
		name string
		err  error
		want int
	}{
		{name: "not found", err: ports.ErrUserNotFound, want: http.StatusNotFound},
		{name: "version conflict", err: ports.ErrAdminUserConflict, want: http.StatusConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &adminUserLifecycleServiceStub{updateErr: test.err}
			handler := mustAdminUserLifecycleHandler(t, service)
			response := serveAuthenticatedAdminLifecycleRequest(t, handler.Update, http.MethodPatch, "/users/user-1", body)
			require.Equal(t, test.want, response.Code)
			require.Equal(t, "user-1", service.updateCommand.UserID)
		})
	}
}

func TestAdminUserLifecycleHandlerResetReturnsAcceptedAndMapsNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &adminUserLifecycleServiceStub{}
	handler := mustAdminUserLifecycleHandler(t, service)
	response := serveAuthenticatedAdminLifecycleRequest(t, handler.RequestPasswordReset, http.MethodPost, "/users/user-2/password/reset", "")
	require.Equal(t, http.StatusAccepted, response.Code)
	require.Equal(t, "{\"status\":\"accepted\"}", response.Body.String())
	require.Equal(t, "user-2", service.resetCommand.UserID)

	service.resetErr = ports.ErrUserNotFound
	response = serveAuthenticatedAdminLifecycleRequest(t, handler.RequestPasswordReset, http.MethodPost, "/users/user-2/password/reset", "")
	require.Equal(t, http.StatusNotFound, response.Code)
}

func TestAdminUserLifecycleHandlerRequiresAuthenticatedSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := mustAdminUserLifecycleHandler(t, &adminUserLifecycleServiceStub{})
	router := gin.New()
	router.POST("/users", handler.Create)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/users", bytes.NewBufferString(`{}`)))
	require.Equal(t, http.StatusUnauthorized, response.Code)
}

type adminUserLifecycleServiceStub struct {
	detail        ports.AdminUserDetail
	createErr     error
	updateErr     error
	resetErr      error
	createCommand identityapp.CreateAdminUserCommand
	updateCommand identityapp.UpdateAdminUserCommand
	resetCommand  identityapp.RequestAdminUserPasswordResetCommand
}

func (stub *adminUserLifecycleServiceStub) Create(_ context.Context, command identityapp.CreateAdminUserCommand) (ports.AdminUserDetail, error) {
	stub.createCommand = command
	return stub.detail, stub.createErr
}
func (stub *adminUserLifecycleServiceStub) Update(_ context.Context, command identityapp.UpdateAdminUserCommand) (ports.AdminUserDetail, error) {
	stub.updateCommand = command
	return stub.detail, stub.updateErr
}
func (stub *adminUserLifecycleServiceStub) RequestPasswordReset(_ context.Context, command identityapp.RequestAdminUserPasswordResetCommand) error {
	stub.resetCommand = command
	return stub.resetErr
}

func mustAdminUserLifecycleHandler(t *testing.T, service adminUserLifecycleExecutor) *AdminUserLifecycleHandler {
	t.Helper()
	handler, err := NewAdminUserLifecycleHandler(service)
	require.NoError(t, err)
	return handler
}

func serveAuthenticatedAdminLifecycleRequest(t *testing.T, action gin.HandlerFunc, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	userID := "018f1f64-7b2a-7c10-8bf2-3c40d5f67585"
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	version := int64(1)
	codec, err := platformcrypto.NewTokenCodec(bytes.Repeat([]byte{0x42}, 32), "identity.session.v1")
	require.NoError(t, err)
	session := identitydomain.Session{
		ID: "session-1", TokenHash: identitydomain.TokenHash(codec.Hash("session-secret")),
		State: identitydomain.SessionStateAuthenticated, UserID: &userID, AuthorizationVersion: &version,
		IdleExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(2 * time.Hour),
	}
	authenticate, err := platformmiddleware.NewSessionAuthentication(platformmiddleware.SessionAuthenticationConfig{
		CookieName: "session", Sessions: adminLifecycleSessionStore{session: session},
		AuthorizationVersions: adminLifecycleAuthorizationVersion{version: version},
		SessionTokens:         codec, Now: func() time.Time { return now },
	})
	require.NoError(t, err)
	router := gin.New()
	router.Use(authenticate)
	routePattern := path
	if strings.HasSuffix(path, "/password/reset") {
		routePattern = "/users/:user_id/password/reset"
	} else if strings.HasPrefix(path, "/users/") {
		routePattern = "/users/:user_id"
	}
	router.Handle(method, routePattern, action)
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: "session", Value: "session-secret"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

type adminLifecycleSessionStore struct{ session identitydomain.Session }

func (store adminLifecycleSessionStore) FindByTokenHash(context.Context, identitydomain.TokenHash) (identitydomain.Session, error) {
	return store.session, nil
}

type adminLifecycleAuthorizationVersion struct{ version int64 }

func (reader adminLifecycleAuthorizationVersion) CurrentAuthorizationVersion(context.Context, string) (int64, error) {
	return reader.version, nil
}

func validAdminLifecycleDetail(now time.Time) ports.AdminUserDetail {
	return ports.AdminUserDetail{
		User: identitydomain.User{
			ID: "018f1f64-7b2a-7c10-8bf2-3c40d5f67585", Email: "person@example.test",
			Status: identitydomain.UserStatusActive, AuthorizationVersion: 1,
			CreatedAt: now.Add(-time.Hour), UpdatedAt: now,
		},
		Profile: identitydomain.Profile{
			UserID: "018f1f64-7b2a-7c10-8bf2-3c40d5f67585", DisplayName: "Person", Timezone: "UTC",
			Version: 1, CreatedAt: now.Add(-time.Hour), UpdatedAt: now,
		},
		EmailVerified: true, Memberships: []ports.AdminUserMembership{},
	}
}
