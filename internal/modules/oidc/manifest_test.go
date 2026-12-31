package oidc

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
	require.Equal(t, modular.TierOptional, manifest.Tier)
	require.True(t, manifest.Disableable)
	for _, permission := range manifest.Permissions {
		require.False(t, permission.Delegable, permission.Key)
	}
	for dialect, bundle := range MigrationModule().Bundles {
		names, err := fs.Glob(bundle, "*.sql")
		require.NoError(t, err, dialect)
		require.Equal(t, []string{"000001_create_oidc.sql"}, names, dialect)
	}
}
