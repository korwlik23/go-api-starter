package settings

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/stretchr/testify/require"
)

func TestSiteThemeDefaultMigrationIsAvailableForEveryDialectAndReversible(t *testing.T) {
	bundles := MigrationModule().Bundles
	for _, dialect := range []database.MigrationDialect{
		database.MigrationDialectPostgres, database.MigrationDialectMariaDB, database.MigrationDialectMySQL,
	} {
		bundle, ok := bundles[dialect]
		require.True(t, ok, dialect)
		migration, err := fs.ReadFile(bundle, "000002_seed_site_theme.sql")
		require.NoError(t, err, dialect)
		contents := string(migration)
		require.Contains(t, contents, "-- +goose Up")
		require.Contains(t, contents, "'site.theme'")
		require.Contains(t, contents, "'aurora'")
		down := strings.SplitN(contents, "-- +goose Down", 2)
		require.Len(t, down, 2, dialect)
		require.Contains(t, down[1], "DELETE FROM system_settings")
	}
}
