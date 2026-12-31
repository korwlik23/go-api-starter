package webhooks

import (
	"io/fs"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/modular"
	"github.com/stretchr/testify/require"
)

func TestManifestIsAnOptionalDisableableModule(t *testing.T) {
	t.Parallel()

	manifest := Manifest()
	require.NoError(t, modular.ValidateManifest(manifest))
	require.Equal(t, "webhooks", manifest.ID)
	require.Equal(t, modular.TierOptional, manifest.Tier)
	require.True(t, manifest.Disableable)
	for _, permission := range manifest.Permissions {
		require.Equal(t, modular.TierOptional, permission.Tier, permission.Key)
	}
	for _, route := range manifest.Routes {
		require.NotEmpty(t, route.Permission, "%s %s must be guarded", route.Method, route.Path)
	}
}

func TestMigrationBundlesCoverEveryDialect(t *testing.T) {
	t.Parallel()

	module := MigrationModule()
	require.Equal(t, "webhooks", module.ID)
	require.Len(t, module.Bundles, 3)
	for dialect, bundle := range module.Bundles {
		names, err := fs.Glob(bundle, "*.sql")
		require.NoError(t, err, dialect)
		require.Equal(t, []string{"000001_create_webhooks.sql"}, names, dialect)
	}
}
