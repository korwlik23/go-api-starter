package api_keys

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
	require.Equal(t, "api_keys", manifest.ID)
	require.Equal(t, modular.TierOptional, manifest.Tier)
	require.True(t, manifest.Disableable)
	require.ElementsMatch(t, []string{"identity", "accounts", "authorization", "audit"}, manifest.Dependencies)
	require.ElementsMatch(t, []modular.Route{
		{Method: "GET", Path: "/api/v1/api-keys", Permission: PermissionReadOwn},
		{Method: "POST", Path: "/api/v1/api-keys", Permission: PermissionManageOwn},
		{Method: "DELETE", Path: "/api/v1/api-keys/:key_id", Permission: PermissionManageOwn},
	}, manifest.Routes)
	for _, permission := range manifest.Permissions {
		require.Equal(t, modular.TierOptional, permission.Tier, permission.Key)
		require.False(t, permission.Delegable, permission.Key)
	}
}

func TestMigrationBundlesCoverEveryDialect(t *testing.T) {
	t.Parallel()

	module := MigrationModule()
	require.Equal(t, "api_keys", module.ID)
	require.Len(t, module.Bundles, 3)
	for dialect, bundle := range module.Bundles {
		names, err := fs.Glob(bundle, "*.sql")
		require.NoError(t, err, dialect)
		require.Equal(t, []string{"000001_create_api_keys.sql"}, names, dialect)
	}
}
