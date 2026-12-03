package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/modular"
	"github.com/stretchr/testify/require"
)

// Optional modules must stay removable: deleting one module directory plus its
// registry line has to leave core, default modules and platform code compiling.
func TestCoreAndPlatformNeverImportOptionalModules(t *testing.T) {
	t.Parallel()

	registry, err := Modules()
	require.NoError(t, err)
	optional := map[string]bool{}
	for _, manifest := range registry.Ordered() {
		if manifest.Tier == modular.TierOptional {
			optional[manifest.ID] = true
		}
	}
	violations, err := optionalImportViolations(filepath.Join("..", ".."), modulePath(t), optional)
	require.NoError(t, err)
	require.Empty(t, violations)
}

func TestOptionalImportViolationsFindsForbiddenImports(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write := func(relative string, body string) {
		path := filepath.Join(root, relative)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	}
	const module = "example.test/api"
	write("internal/modules/publishing/service.go",
		"package publishing\nimport _ \"example.test/api/internal/modules/webhooks/ports\"\n")
	write("internal/platform/cache/cache.go",
		"package cache\nimport _ \"example.test/api/internal/modules/webhooks\"\n")
	write("internal/modules/webhooks/service.go",
		"package webhooks\nimport _ \"example.test/api/internal/modules/api_keys\"\n")
	write("internal/modules/search/service.go",
		"package search\nimport _ \"example.test/api/internal/modules/publishing\"\n")

	violations, err := optionalImportViolations(root, module, map[string]bool{
		"webhooks": true, "api_keys": true, "search": true,
	})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{
		"internal/modules/publishing/service.go imports optional module webhooks",
		"internal/platform/cache/cache.go imports optional module webhooks",
	}, violations)
}

func modulePath(t *testing.T) string {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	require.NoError(t, err)
	path, err := goModulePath(raw)
	require.NoError(t, err)
	return path
}
