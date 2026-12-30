package http

import (
	"context"
	"errors"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	flagsapp "github.com/korwlik23/go-api-starter/internal/modules/feature_flags/application"
	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/ports"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/stretchr/testify/require"
)

type serviceStub struct {
	err     error
	actor   flagsapp.Actor
	key     string
	values  domain.Values
	version int64
}

var storedFlag = domain.Flag{Key: "beta", Description: "internal note", Enabled: true, RolloutPercentage: 25, Public: true, Version: 3, UpdatedAt: time.Unix(0, 0)}

func (stub *serviceStub) List(context.Context) ([]domain.Flag, error) {
	return []domain.Flag{storedFlag}, stub.err
}

func (stub *serviceStub) ListPublic(context.Context) ([]domain.Flag, error) {
	return []domain.Flag{storedFlag}, stub.err
}

func (stub *serviceStub) Evaluate(_ context.Context, userID string) (map[string]bool, error) {
	stub.actor.UserID = userID
	return map[string]bool{"beta": true}, stub.err
}

func (stub *serviceStub) Create(_ context.Context, actor flagsapp.Actor, key string, values domain.Values) (domain.Flag, error) {
	stub.actor, stub.key, stub.values = actor, key, values
	return storedFlag, stub.err
}

func (stub *serviceStub) Update(_ context.Context, actor flagsapp.Actor, key string, values domain.Values, version int64) (domain.Flag, error) {
	stub.actor, stub.key, stub.values, stub.version = actor, key, values, version
	return storedFlag, stub.err
}

func (stub *serviceStub) Delete(_ context.Context, actor flagsapp.Actor, key string) error {
	stub.actor, stub.key = actor, key
	return stub.err
}

func perform(t *testing.T, stub *serviceStub, signedIn bool, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	handler, err := NewHandler(stub)
	require.NoError(t, err)
	router := gin.New()
	router.Use(func(ctx *gin.Context) {
		if signedIn {
			requestContext := platformmiddleware.WithPendingPrincipal(ctx.Request.Context(), "user")
			requestContext, _ = platformmiddleware.PromotePendingPrincipal(requestContext)
			ctx.Request = ctx.Request.WithContext(requestContext)
		}
	})
	router.GET("/feature-flags", handler.List)
	router.POST("/feature-flags", handler.Create)
	router.PUT("/feature-flags/:flag_key", handler.Update)
	router.DELETE("/feature-flags/:flag_key", handler.Delete)
	router.GET("/me/feature-flags", handler.Evaluate)
	router.GET("/public/flags", handler.Public)
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestWritesPassTheRequestThrough(t *testing.T) {
	stub := &serviceStub{}
	created := perform(t, stub, true, "POST", "/feature-flags", `{"key":"beta","description":"d","enabled":false,"rollout_percentage":0,"public":false}`, nil)
	require.Equal(t, nethttp.StatusCreated, created.Code)
	require.Equal(t, "beta", stub.key)
	require.Equal(t, domain.Values{Description: "d"}, stub.values)

	updated := perform(t, stub, true, "PUT", "/feature-flags/beta", `{"description":"","enabled":true,"rollout_percentage":25,"public":true,"expected_version":2}`, nil)
	require.Equal(t, nethttp.StatusOK, updated.Code)
	require.JSONEq(t, `{"key":"beta","description":"internal note","enabled":true,"rollout_percentage":25,"public":true,"version":3,"updated_at":"1970-01-01T00:00:00Z"}`, updated.Body.String())
	require.Equal(t, domain.Values{Enabled: true, RolloutPercentage: 25, Public: true}, stub.values)
	require.Equal(t, int64(2), stub.version)
	require.Equal(t, "user", stub.actor.UserID)

	require.Equal(t, nethttp.StatusNoContent, perform(t, stub, true, "DELETE", "/feature-flags/beta", "", nil).Code)
}

func TestIncompleteOrUnknownBodiesAreRefused(t *testing.T) {
	for _, body := range []string{
		``, `{`,
		`{"description":"","rollout_percentage":25,"public":true,"expected_version":2}`,
		`{"description":"","enabled":true,"rollout_percentage":25,"public":true}`,
		`{"description":"","enabled":true,"rollout_percentage":25,"public":true,"expected_version":2,"extra":1}`,
		`{"description":"` + strings.Repeat("a", maxBodyBytes) + `","enabled":true,"rollout_percentage":25,"public":true,"expected_version":2}`,
	} {
		stub := &serviceStub{}
		require.Equal(t, nethttp.StatusBadRequest, perform(t, stub, true, "PUT", "/feature-flags/beta", body, nil).Code)
		require.Empty(t, stub.key, "the service must not be called")
	}
}

func TestErrorsMapToStatusesWithoutDetails(t *testing.T) {
	for err, status := range map[error]int{
		domain.ErrInvalidFlag:           nethttp.StatusBadRequest,
		ports.ErrNotFound:               nethttp.StatusNotFound,
		ports.ErrKeyTaken:               nethttp.StatusConflict,
		domain.ErrVersionConflict:       nethttp.StatusConflict,
		errors.New("password=database"): nethttp.StatusInternalServerError,
	} {
		response := perform(t, &serviceStub{err: err}, true, "DELETE", "/feature-flags/beta", "", nil)
		require.Equal(t, status, response.Code, err)
		require.NotContains(t, response.Body.String(), "password=database")
	}
}

func TestSignedOutCallersCannotWriteOrEvaluate(t *testing.T) {
	for _, target := range [][2]string{
		{"POST", "/feature-flags"}, {"PUT", "/feature-flags/beta"}, {"DELETE", "/feature-flags/beta"}, {"GET", "/me/feature-flags"},
	} {
		require.Equal(t, nethttp.StatusUnauthorized, perform(t, &serviceStub{}, false, target[0], target[1], "{}", nil).Code, target)
	}
}

func TestEvaluateDecidesForTheCaller(t *testing.T) {
	stub := &serviceStub{}
	response := perform(t, stub, true, "GET", "/me/feature-flags", "", nil)
	require.Equal(t, nethttp.StatusOK, response.Code)
	require.JSONEq(t, `{"flags":{"beta":true}}`, response.Body.String())
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	require.Equal(t, "user", stub.actor.UserID)
}

func TestPublicFlagsAreCacheableAndHideInternalFields(t *testing.T) {
	response := perform(t, &serviceStub{}, false, "GET", "/public/flags", "", nil)
	require.Equal(t, nethttp.StatusOK, response.Code)
	require.Equal(t, `{"items":[{"enabled":true,"key":"beta","rollout_percentage":25}]}`, response.Body.String())
	require.Contains(t, response.Header().Get("Cache-Control"), "public, max-age=60")
	etag := response.Header().Get("ETag")
	require.NotEmpty(t, etag)
	cached := perform(t, &serviceStub{}, false, "GET", "/public/flags", "", map[string]string{"If-None-Match": "W/" + etag})
	require.Equal(t, nethttp.StatusNotModified, cached.Code)
	require.Empty(t, cached.Body.String())

	failed := perform(t, &serviceStub{err: errors.New("down")}, false, "GET", "/public/flags", "", nil)
	require.Equal(t, nethttp.StatusInternalServerError, failed.Code)
	require.Equal(t, "no-store", failed.Header().Get("Cache-Control"))
	require.Empty(t, failed.Header().Get("ETag"))
}
