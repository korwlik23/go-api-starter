package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/korwlik23/go-api-starter/internal/modular"
	"github.com/stretchr/testify/require"
)

func TestModuleRouteGateHidesRoutesOfDisabledModules(t *testing.T) {
	t.Parallel()

	registry := gateRegistry(t)
	router := gatedRouter(t, registry, map[string]bool{
		"core_base": true, "optional_keys": false,
	})

	require.Equal(t, http.StatusNotFound, serve(router, "GET", "/api/v1/keys"))
	require.Equal(t, http.StatusNotFound, serve(router, "DELETE", "/api/v1/keys/abc"))
	require.Equal(t, http.StatusOK, serve(router, "GET", "/api/v1/base"))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest("GET", "/api/v1/keys", nil))
	require.Contains(t, recorder.Body.String(), `"code":"not_found"`)
}

func TestModuleRouteGatePassesRoutesOfEnabledModules(t *testing.T) {
	t.Parallel()

	router := gatedRouter(t, gateRegistry(t), map[string]bool{
		"core_base": true, "optional_keys": true,
	})
	require.Equal(t, http.StatusOK, serve(router, "GET", "/api/v1/keys"))
	require.Equal(t, http.StatusOK, serve(router, "DELETE", "/api/v1/keys/abc"))
}

func TestModuleRouteGateIgnoresUndeclaredAndUnmatchedRoutes(t *testing.T) {
	t.Parallel()

	router := gatedRouter(t, gateRegistry(t), map[string]bool{
		"core_base": true, "optional_keys": false,
	})
	require.Equal(t, http.StatusOK, serve(router, "GET", "/healthz"))
	require.Equal(t, http.StatusNotFound, serve(router, "GET", "/nowhere"))
}

func TestModuleRouteGateRejectsMissingInput(t *testing.T) {
	t.Parallel()

	_, err := newModuleRouteGate(nil, map[string]bool{})
	require.Error(t, err)
	_, err = newModuleRouteGate(gateRegistry(t), nil)
	require.Error(t, err)
}

func gateRegistry(t *testing.T) *modular.Registry {
	t.Helper()

	migrations := []modular.Migration{{Dialect: "postgres"}, {Dialect: "mariadb"}, {Dialect: "mysql"}}
	registry, err := modular.NewRegistry([]modular.Manifest{
		{
			ID: "core_base", Tier: modular.TierCore, Migrations: migrations,
			Routes: []modular.Route{{Method: "GET", Path: "/api/v1/base"}},
		},
		{
			ID: "optional_keys", Tier: modular.TierOptional, Disableable: true,
			Dependencies: []string{"core_base"}, Migrations: migrations,
			Routes: []modular.Route{
				{Method: "GET", Path: "/api/v1/keys"},
				{Method: "DELETE", Path: "/api/v1/keys/:key_id"},
			},
		},
	})
	require.NoError(t, err)
	return registry
}

// gatedRouter registers an OK handler for every manifest route plus /healthz,
// the way the real runtime registers handlers regardless of module state.
func gatedRouter(t *testing.T, registry *modular.Registry, enabled map[string]bool) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)
	gate, err := newModuleRouteGate(registry, enabled)
	require.NoError(t, err)
	router := gin.New()
	router.Use(gate)
	ok := func(ctx *gin.Context) { ctx.Status(http.StatusOK) }
	router.GET("/healthz", ok)
	for _, manifest := range registry.Ordered() {
		for _, route := range manifest.Routes {
			router.Handle(route.Method, route.Path, ok)
		}
	}
	return router
}

func serve(router http.Handler, method string, path string) int {
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(method, path, strings.NewReader("")))
	return recorder.Code
}
