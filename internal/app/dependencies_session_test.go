package app

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	identitygorm "github.com/korwlik23/go-api-starter/internal/modules/identity/adapters/gorm"
	identityredis "github.com/korwlik23/go-api-starter/internal/modules/identity/adapters/redis"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"
)

func TestSessionStorageSendsEveryWriteToTheSelectedStore(t *testing.T) {
	t.Parallel()

	db, transaction := &gormdb.DB{}, &gormdb.DB{}
	storage, err := buildSessionStorage(config.SessionConfig{Store: "database"}, db, nil)
	require.NoError(t, err)
	require.IsType(t, &identitygorm.SessionRepository{}, storage.store)
	require.NotSame(t, storage.store, storage.bind(transaction))
	require.IsType(t, &identitygorm.SessionRepository{}, storage.bindRevoker(transaction))

	client, err := buildRedisClient(context.Background(), config.RedisConfig{
		Enabled: true, Address: miniredis.RunT(t).Addr(),
	}, "shop", slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	storage, err = buildSessionStorage(config.SessionConfig{Store: "redis"}, db, client)
	require.NoError(t, err)
	require.IsType(t, &identityredis.SessionRepository{}, storage.store)
	require.Same(t, storage.store, storage.bind(transaction))
	require.Same(t, storage.store, storage.bindRevoker(transaction))

	for _, store := range []string{"redis", "memory"} {
		_, err = buildSessionStorage(config.SessionConfig{Store: store}, db, nil)
		require.Error(t, err)
	}
}

// Code that edits the sessions table directly would leave sessions alive when
// they are stored in Redis.
func TestOnlyTheSessionRepositoryTouchesTheSessionsTable(t *testing.T) {
	t.Parallel()

	direct := regexp.MustCompile(`"sessions"|sessionRecord\{|(?i)\b(from|join|update|into) sessions\b`)
	found := []string{}
	require.NoError(t, filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err == nil && direct.Match(source) {
			found = append(found, filepath.ToSlash(path))
		}
		return err
	}))
	require.Equal(t, []string{"../modules/identity/adapters/gorm/session_repository.go"}, found)
}
