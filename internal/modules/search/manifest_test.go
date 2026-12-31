package search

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
	require.Equal(t, "search", manifest.ID)
	require.Equal(t, modular.TierOptional, manifest.Tier)
	require.True(t, manifest.Disableable)
	for _, permission := range manifest.Permissions {
		require.Equal(t, modular.TierOptional, permission.Tier, permission.Key)
	}
}

func TestMigrationBundlesCoverEveryDialect(t *testing.T) {
	t.Parallel()

	module := MigrationModule()
	require.Equal(t, "search", module.ID)
	require.Len(t, module.Bundles, 3)
	for dialect, bundle := range module.Bundles {
		names, err := fs.Glob(bundle, "*.sql")
		require.NoError(t, err, dialect)
		require.Equal(t, []string{"000001_create_search_index.sql"}, names, dialect)
	}
}
