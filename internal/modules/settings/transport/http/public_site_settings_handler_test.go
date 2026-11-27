package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	settingsapp "github.com/korwlik23/go-api-starter/internal/modules/settings/application"
	settingsdomain "github.com/korwlik23/go-api-starter/internal/modules/settings/domain"
	"github.com/stretchr/testify/require"
)

func TestPublicSiteSettingsHandlerReturnsOnlyCacheableAllowListedTheme(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler, err := NewPublicSiteSettingsHandler(publicSiteSettingsQueryFake{
		settings: settingsapp.SiteSettings{Theme: settingsdomain.SiteThemeMidnight},
	})
	require.NoError(t, err)
	router := gin.New()
	router.GET("/api/v1/public/site-settings", handler.Get)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/public/site-settings", nil))

	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, `{"theme":"midnight"}`, response.Body.String())
	require.Equal(t, "public, max-age=300, stale-while-revalidate=60", response.Header().Get("Cache-Control"))
	etag := response.Header().Get("ETag")
	require.NotEmpty(t, etag)

	conditional := httptest.NewRequest(http.MethodGet, "/api/v1/public/site-settings", nil)
	conditional.Header.Set("If-None-Match", etag)
	notModified := httptest.NewRecorder()
	router.ServeHTTP(notModified, conditional)
	require.Equal(t, http.StatusNotModified, notModified.Code)
	require.Empty(t, notModified.Body.String())
}

func TestPublicSiteSettingsHandlerDoesNotCacheFailures(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler, err := NewPublicSiteSettingsHandler(publicSiteSettingsQueryFake{err: errors.New("database unavailable")})
	require.NoError(t, err)
	router := gin.New()
	router.GET("/api/v1/public/site-settings", handler.Get)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/public/site-settings", nil))
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	require.Empty(t, response.Header().Get("ETag"))
	require.NotContains(t, response.Body.String(), "database unavailable")
}

type publicSiteSettingsQueryFake struct {
	settings settingsapp.SiteSettings
	err      error
}

func (fake publicSiteSettingsQueryFake) Execute(context.Context) (settingsapp.SiteSettings, error) {
	return fake.settings, fake.err
}
