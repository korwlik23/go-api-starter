package gorm_test

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/korwlik23/go-api-starter/internal/app"
	apikeysgorm "github.com/korwlik23/go-api-starter/internal/modules/api_keys/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	"github.com/korwlik23/go-api-starter/tests/testsupport"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"
)

func TestRepositoryStoresOwnerScopedKeys(t *testing.T) {
	db := integrationDatabase(t)
	ctx := context.Background()
	repository, err := apikeysgorm.NewRepository(db)
	require.NoError(t, err)

	accountID := insertAccount(t, db)
	owner := insertUser(t, db)
	stranger := insertUser(t, db)
	now := time.Now().UTC().Truncate(time.Second)
	expires := now.Add(24 * time.Hour)

	key := newIntegrationKey(t, accountID, owner, "ab12cd34", &expires, now)
	require.NoError(t, repository.Create(ctx, key))
	clash := newIntegrationKey(t, accountID, owner, "ab12cd34", nil, now)
	require.ErrorIs(t, repository.Create(ctx, clash), ports.ErrPrefixTaken)

	listed, err := repository.ListForOwner(ctx, accountID, owner)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.Equal(t, key.ID, listed[0].ID)
	require.Equal(t, key.Scopes, listed[0].Scopes)
	require.True(t, expires.Equal(*listed[0].ExpiresAt))
	empty, err := repository.ListForOwner(ctx, accountID, stranger)
	require.NoError(t, err)
	require.Empty(t, empty)

	found, err := repository.FindByPrefix(ctx, "ab12cd34")
	require.NoError(t, err)
	require.Equal(t, key.SecretHash, found.SecretHash)
	require.Equal(t, owner, found.OwnerUserID)
	_, err = repository.FindByPrefix(ctx, "zz99zz99")
	require.ErrorIs(t, err, ports.ErrNotFound)
	_, err = repository.FindForOwner(ctx, accountID, stranger, key.ID)
	require.ErrorIs(t, err, ports.ErrNotFound)
	_, err = repository.Revoke(ctx, accountID, stranger, key.ID, now)
	require.ErrorIs(t, err, ports.ErrNotFound)

	require.NoError(t, repository.TouchLastUsed(ctx, key.ID, now))
	require.NoError(t, repository.TouchLastUsed(ctx, key.ID, now.Add(30*time.Second)))
	touched, err := repository.FindForOwner(ctx, accountID, owner, key.ID)
	require.NoError(t, err)
	require.True(t, now.Equal(*touched.LastUsedAt), "a second use within a minute is not written")
	require.NoError(t, repository.TouchLastUsed(ctx, key.ID, now.Add(2*time.Minute)))
	touched, err = repository.FindForOwner(ctx, accountID, owner, key.ID)
	require.NoError(t, err)
	require.True(t, now.Add(2*time.Minute).Equal(*touched.LastUsedAt))

	revoked, err := repository.Revoke(ctx, accountID, owner, key.ID, now)
	require.NoError(t, err)
	require.True(t, now.Equal(*revoked.RevokedAt))
	again, err := repository.Revoke(ctx, accountID, owner, key.ID, now.Add(time.Hour))
	require.NoError(t, err)
	require.True(t, now.Equal(*again.RevokedAt), "revoking twice keeps the first time")
}

func newIntegrationKey(t *testing.T, accountID, owner, prefix string, expires *time.Time, now time.Time) domain.APIKey {
	t.Helper()

	key, err := domain.NewKey(domain.NewKeyInput{
		ID: uuid.Must(uuid.NewV7()).String(), AccountID: accountID, OwnerUserID: owner,
		Name: "integration", Prefix: prefix, SecretHash: [32]byte{7},
		Scopes:    []string{"media.assets.read.own", "publishing.pages.read.own"},
		ExpiresAt: expires, Now: now,
	})
	require.NoError(t, err)
	return key
}

func insertAccount(t *testing.T, db *gormdb.DB) string {
	t.Helper()

	id := uuid.Must(uuid.NewV7()).String()
	encoded, err := databaseid.Encode(db.Dialector.Name(), id)
	require.NoError(t, err)
	require.NoError(t, db.Table("accounts").Create(map[string]any{
		"id": encoded, "slug": "k" + id[len(id)-12:], "status": "active",
	}).Error)
	return id
}

func insertUser(t *testing.T, db *gormdb.DB) string {
	t.Helper()

	id := uuid.Must(uuid.NewV7()).String()
	encoded, err := databaseid.Encode(db.Dialector.Name(), id)
	require.NoError(t, err)
	require.NoError(t, db.Table("users").Create(map[string]any{
		"id": encoded, "normalized_email": id + "@example.test", "status": "active",
	}).Error)
	return id
}

func integrationDatabase(t *testing.T) *gormdb.DB {
	t.Helper()

	if os.Getenv("RUN_DATABASE_INTEGRATION_TESTS") != "1" {
		t.Skip("database integration test is disabled")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	cfg := config.DatabaseConfig{
		Driver: requiredEnv(t, "DB_DRIVER"), Flavor: os.Getenv("DB_FLAVOR"),
		Host: requiredEnv(t, "DB_HOST"), Port: envInt(t, "DB_PORT"),
		Name: requiredEnv(t, "DB_NAME"), User: requiredEnv(t, "DB_USER"),
		Password: requiredEnv(t, "DB_PASSWORD"), TLSMode: requiredEnv(t, "DB_TLS_MODE"),
		TimeZone: requiredEnv(t, "DB_TIME_ZONE"), ConnectTimeout: envDuration(t, "DB_CONNECT_TIMEOUT"),
		MigrationLockTimeout:  envDuration(t, "DB_MIGRATION_LOCK_TIMEOUT"),
		MaxOpenConnections:    envInt(t, "DB_MAX_OPEN_CONNECTIONS"),
		MaxIdleConnections:    envInt(t, "DB_MAX_IDLE_CONNECTIONS"),
		ConnectionMaxLifetime: envDuration(t, "DB_CONNECTION_MAX_LIFETIME"),
	}
	require.NoError(t, testsupport.RequireDisposableDatabase(
		config.Config{App: config.AppConfig{Environment: config.Environment(os.Getenv("APP_ENV"))}, Database: cfg},
		os.Getenv("ALLOW_TEST_DATABASE_RESET"),
	))
	db, err := database.Open(ctx, cfg)
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	migrator, err := database.NewMigrator(sqlDB, cfg, app.MigrationModules())
	require.NoError(t, err)
	require.NoError(t, migrator.Up(ctx))
	return db
}

func requiredEnv(t *testing.T, key string) string {
	t.Helper()
	value := os.Getenv(key)
	require.NotEmpty(t, value, key)
	return value
}

func envInt(t *testing.T, key string) int {
	t.Helper()
	value, err := strconv.Atoi(requiredEnv(t, key))
	require.NoError(t, err, key)
	return value
}

func envDuration(t *testing.T, key string) time.Duration {
	t.Helper()
	value, err := time.ParseDuration(requiredEnv(t, key))
	require.NoError(t, err, key)
	return value
}
