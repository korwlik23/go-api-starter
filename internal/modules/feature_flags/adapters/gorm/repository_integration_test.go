package gorm_test

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/app"
	flagsgorm "github.com/korwlik23/go-api-starter/internal/modules/feature_flags/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/tests/testsupport"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"
)

func TestRepositoryStoresVersionedFlags(t *testing.T) {
	db := integrationDatabase(t)
	ctx := context.Background()
	repository, err := flagsgorm.NewRepository(plainConnection{db: db})
	require.NoError(t, err)
	now := time.Now().UTC().Truncate(time.Second)

	flag, err := domain.NewFlag("checkout.new-form", domain.Values{Description: "ฟอร์มใหม่", Enabled: true, RolloutPercentage: 25, Public: true}, now)
	require.NoError(t, err)
	other, err := domain.NewFlag("beta", domain.Values{}, now)
	require.NoError(t, err)
	require.NoError(t, repository.Create(ctx, flag))
	require.NoError(t, repository.Create(ctx, other))
	require.ErrorIs(t, repository.Create(ctx, flag), ports.ErrKeyTaken)

	listed, err := repository.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []domain.Flag{other, flag}, listed)

	off, err := flag.Update(domain.Values{}, 1, now.Add(time.Minute))
	require.NoError(t, err)
	require.NoError(t, repository.Update(ctx, off, 1))
	require.ErrorIs(t, repository.Update(ctx, off, 1), domain.ErrVersionConflict)
	found, err := repository.Find(ctx, flag.Key)
	require.NoError(t, err)
	require.Equal(t, off, found, "false and zero values must be saved")

	require.NoError(t, repository.Delete(ctx, flag.Key))
	require.ErrorIs(t, repository.Delete(ctx, flag.Key), ports.ErrNotFound)
	_, err = repository.Find(ctx, flag.Key)
	require.ErrorIs(t, err, ports.ErrNotFound)
}

type plainConnection struct{ db *gormdb.DB }

func (connection plainConnection) Connection(ctx context.Context) (*gormdb.DB, error) {
	return connection.db.WithContext(ctx), nil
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
