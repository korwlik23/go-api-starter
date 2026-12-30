package app

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/korwlik23/go-api-starter/internal/platform/cache"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestCacheStoreSelectsTheAdapter(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)
	store, err := buildCacheStore(config.CacheConfig{Store: "memory"}, nil, logger, nil)
	require.NoError(t, err)
	require.IsType(t, &cache.Memory{}, store)

	for _, name := range []string{"redis", "file"} {
		store, err = buildCacheStore(config.CacheConfig{Store: name}, nil, logger, nil)
		require.Error(t, err)
		require.Nil(t, store)
	}
}

func TestRedisCacheOutageIsLoggedAndDoesNotFailTheMutation(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	client, err := buildRedisClient(context.Background(), config.RedisConfig{
		Enabled: true, Address: server.Addr(),
	}, "shop", logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	store, err := buildCacheStore(config.CacheConfig{Store: "redis"}, client, logger, nil)
	require.NoError(t, err)

	key := cache.Key{Version: 1, Namespace: "publishing.content", AccountID: "a", ContentID: "c", Locale: "th", Path: "/"}
	require.NoError(t, store.Set(context.Background(), key, []byte("x"), cache.SetOptions{}))
	require.Len(t, server.Keys(), 2)
	for _, name := range server.Keys() {
		require.Contains(t, name, "shop:cache:")
	}
	require.Empty(t, logs.String())

	server.Close()
	_, err = store.Invalidate(context.Background(), cache.Invalidation{AccountID: "a"})
	require.NoError(t, err)
	require.Contains(t, logs.String(), `"operation":"invalidate"`)
	require.Contains(t, logs.String(), "redis: unavailable")
}
