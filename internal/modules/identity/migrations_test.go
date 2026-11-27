package identity

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/stretchr/testify/require"
)

func TestEmailVerificationMigrationExistsForEveryDialectWithRollback(t *testing.T) {
	module := MigrationModule()
	for _, dialect := range []database.MigrationDialect{
		database.MigrationDialectPostgres,
		database.MigrationDialectMariaDB,
		database.MigrationDialectMySQL,
	} {
		bundle := module.Bundles[dialect]
		migration, err := fs.ReadFile(bundle, "000008_identity_profile_verification.sql")
		require.NoError(t, err, dialect)
		sql := string(migration)
		up, down, found := strings.Cut(sql, "-- +goose Down")
		require.True(t, found, dialect)
		require.Contains(t, up, "email_verified_at")
		require.Contains(t, up, "UPDATE users")
		require.Contains(t, down, "DROP COLUMN email_verified_at")
	}
}
