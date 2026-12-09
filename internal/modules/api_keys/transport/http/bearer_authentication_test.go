package http

import (
	"context"
	"errors"
	nethttp "net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	apikeysapp "github.com/korwlik23/go-api-starter/internal/modules/api_keys/application"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/principal"
	"github.com/stretchr/testify/require"
)

type authenticatorStub struct {
	principal apikeysapp.Principal
	err       error
	calls     int
}

func (stub *authenticatorStub) Execute(context.Context, string) (apikeysapp.Principal, error) {
	stub.calls++
	return stub.principal, stub.err
}

type observed struct {
	sessionRan bool
	pending    bool
	scopes     []string
}

func bearerRouter(t *testing.T, keys *authenticatorStub, seen *observed) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	middleware, err := NewBearerAuthentication(BearerAuthenticationConfig{
		Sessions:   func(ctx *gin.Context) { seen.sessionRan = true; ctx.Next() },
		CookieName: "session", Keys: keys,
	})
	require.NoError(t, err)
	router := gin.New()
	router.Use(middleware)
	router.GET("/probe", func(ctx *gin.Context) {
		_, seen.pending = platformmiddleware.PromotePendingPrincipal(ctx.Request.Context())
		seen.scopes, _ = principal.Restriction(ctx.Request.Context())
		ctx.Status(nethttp.StatusNoContent)
	})
	return router
}

func serve(router *gin.Engine, authorization string, cookie bool) *httptest.ResponseRecorder {
	request := httptest.NewRequest(nethttp.MethodGet, "/probe", nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	if cookie {
		request.AddCookie(&nethttp.Cookie{Name: "session", Value: "s"})
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestBearerAuthenticationLeavesCookieRequestsToSessions(t *testing.T) {
	keys, seen := &authenticatorStub{}, &observed{}
	response := serve(bearerRouter(t, keys, seen), "", true)
	require.Equal(t, nethttp.StatusNoContent, response.Code)
	require.True(t, seen.sessionRan)
	require.Zero(t, keys.calls)

	keys, seen = &authenticatorStub{}, &observed{}
	serve(bearerRouter(t, keys, seen), "Basic dXNlcjpwYXNz", false)
	require.True(t, seen.sessionRan, "non-bearer schemes keep the old behaviour")
	require.Zero(t, keys.calls)
}

func TestBearerAuthenticationSetsAPendingRestrictedPrincipal(t *testing.T) {
	keys := &authenticatorStub{principal: apikeysapp.Principal{OwnerUserID: "owner", AccountID: "account", Scopes: []string{"cms.pages.read.any"}}}
	seen := &observed{}

	response := serve(bearerRouter(t, keys, seen), "Bearer ak_abcdefgh_secret", false)

	require.Equal(t, nethttp.StatusNoContent, response.Code)
	require.False(t, seen.sessionRan)
	require.True(t, seen.pending)
	require.Equal(t, []string{"cms.pages.read.any"}, seen.scopes)
}

func TestBearerAuthenticationRefusesBadKeysAndMixedCredentials(t *testing.T) {
	keys, seen := &authenticatorStub{err: apikeysapp.ErrUnauthenticated}, &observed{}
	response := serve(bearerRouter(t, keys, seen), "Bearer ak_abcdefgh_wrong", false)
	require.Equal(t, nethttp.StatusUnauthorized, response.Code)
	require.Contains(t, response.Header().Get("WWW-Authenticate"), "Bearer")

	keys, seen = &authenticatorStub{}, &observed{}
	response = serve(bearerRouter(t, keys, seen), "Bearer ak_abcdefgh_secret", true)
	require.Equal(t, nethttp.StatusBadRequest, response.Code)
	require.Zero(t, keys.calls)

	keys, seen = &authenticatorStub{err: errors.New("db down")}, &observed{}
	response = serve(bearerRouter(t, keys, seen), "Bearer ak_abcdefgh_secret", false)
	require.Equal(t, nethttp.StatusInternalServerError, response.Code)
	require.NotContains(t, response.Body.String(), "db down")
}
