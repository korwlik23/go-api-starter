package app

import (
	"context"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modular"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/tests/testsupport"
	"github.com/stretchr/testify/require"
)

// TestModuleMatrixRunsTheRealAPI starts the whole API against a real database
// with no optional module, with each one alone, with all of them, and with all
// of them turned off again. Each change runs migrate first, as in a deployment.
func TestModuleMatrixRunsTheRealAPI(t *testing.T) {
	if os.Getenv("RUN_DATABASE_INTEGRATION_TESTS") != "1" {
		t.Skip("database integration test is disabled")
	}
	registry, err := Modules()
	require.NoError(t, err)
	matrix, all := [][]string{nil}, []string{}
	for _, manifest := range registry.Ordered() {
		if manifest.Tier == modular.TierOptional {
			matrix = append(matrix, withOptionalDependencies(registry, manifest))
			all = append(all, manifest.ID)
		}
	}
	matrix = append(matrix, all, nil)

	base := bootstrapIntegrationLookup(t)
	cfg, err := config.Load(base)
	require.NoError(t, err)
	require.NoError(t, testsupport.RequireDisposableDatabase(cfg, os.Getenv("ALLOW_TEST_DATABASE_RESET")))

	for _, modules := range matrix {
		name := strings.Join(modules, ",")
		if name == "" {
			name = "core only"
		}
		t.Run(name, func(t *testing.T) {
			lookup := matrixLookup(t, base, modules)
			require.NoError(t, Migrate(t.Context(), lookup))
			address := startMatrixAPI(t, lookup)
			enabled, err := enabledModuleConfiguration(registry, modules)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, matrixStatus(t, address, http.MethodGet, "/readyz"))
			require.Equal(t, http.StatusOK, matrixStatus(t, address, http.MethodGet, "/api/v1/locales"))
			for _, manifest := range registry.Ordered() {
				if manifest.Tier != modular.TierOptional {
					continue
				}
				for _, route := range manifest.Routes {
					status := matrixStatus(t, address, route.Method, samplePath(route.Path))
					switch {
					case !enabled[manifest.ID]:
						require.Equal(t, http.StatusNotFound, status, "%s %s is off", route.Method, route.Path)
					case strings.HasPrefix(route.Path, "/api/v1/auth/") && route.Method != http.MethodGet:
						require.Equal(t, http.StatusForbidden, status, "%s %s needs a CSRF token", route.Method, route.Path)
					case route.Permission != "":
						require.Contains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, status,
							"%s %s needs a signed-in user", route.Method, route.Path)
					default:
						// A search needs a real language and something to look for.
						path := strings.Replace(route.Path, "/public/search/:locale", "/public/search/th?q=home", 1)
						want := http.StatusOK
						if route.Method != http.MethodGet {
							want = http.StatusBadRequest // the matrix sends no body
						}
						require.Equal(t, want, matrixStatus(t, address, route.Method, path), "%s %s is public", route.Method, route.Path)
					}
				}
			}
		})
	}
}

func matrixLookup(t *testing.T, base config.LookupFunc, modules []string) config.LookupFunc {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, listener.Close())
	overrides := map[string]string{
		"HTTP_ADDRESS":       listener.Addr().String(),
		"MODULES_ENABLED":    strings.Join(modules, ","),
		"MEDIA_STORAGE_ROOT": t.TempDir(),
		"MAIL_LOCAL_ROOT":    t.TempDir(),
		"PUBLIC_ACCOUNT_ID":  "018f1f64-7b2a-7c10-8bf2-3c40d5f67585",
	}
	return func(key string) (string, bool) {
		if value, exists := overrides[key]; exists {
			return value, true
		}
		return base(key)
	}
}

func startMatrixAPI(t *testing.T, lookup config.LookupFunc) string {
	t.Helper()

	address, _ := lookup("HTTP_ADDRESS")
	ctx, stop := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- runApplication(ctx, func() (config.Config, error) {
			return config.Load(lookup)
		}, config.Validate, buildPublicRuntime)
	}()
	t.Cleanup(func() {
		stop()
		require.NoError(t, <-result)
	})
	require.Eventually(t, func() bool {
		connection, err := net.DialTimeout("tcp", address, time.Second)
		if err != nil {
			return false
		}
		return connection.Close() == nil
	}, 15*time.Second, 50*time.Millisecond, "the API did not start")
	return address
}

func matrixStatus(t *testing.T, address, method, path string) int {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), method, "http://"+address+path, http.NoBody)
	require.NoError(t, err)
	client := http.Client{Timeout: 10 * time.Second}
	response, err := client.Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	return response.StatusCode
}
