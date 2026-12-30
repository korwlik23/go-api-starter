package cache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/redis"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestRedisCacheIsSharedBetweenInstancesOfOneApp(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	ctx, key := context.Background(), contractKey("account-1", "content-1", "th", "/home")
	first := newTestRedis(t, server.Addr(), "shop", nil)
	second := newTestRedis(t, server.Addr(), "shop", nil)
	otherApp := newTestRedis(t, server.Addr(), "blog", nil)

	require.NoError(t, first.Set(ctx, key, []byte("shop"), SetOptions{}))
	require.NoError(t, otherApp.Set(ctx, key, []byte("blog"), SetOptions{}))
	removed, err := second.Invalidate(ctx, Invalidation{AccountID: "account-1"})
	require.NoError(t, err)
	require.Equal(t, 1, removed)

	lookup, err := first.Get(ctx, key)
	require.NoError(t, err)
	require.False(t, lookup.Found)
	lookup, err = otherApp.Get(ctx, key)
	require.NoError(t, err)
	require.Equal(t, []byte("blog"), lookup.Value)
}

func TestRedisCacheTreatsAnOutageAsAMiss(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	var failures []string
	shared := newTestRedis(t, server.Addr(), "shop", func(options *RedisOptions) {
		options.OnFailure = func(operation string, err error) {
			require.ErrorIs(t, err, redis.ErrUnavailable)
			failures = append(failures, operation)
		}
	})
	ctx, key := context.Background(), contractKey("account-1", "content-1", "th", "/home")
	require.NoError(t, shared.Set(ctx, key, []byte("x"), SetOptions{}))
	server.Close()

	lookup, err := shared.Get(ctx, key)
	require.NoError(t, err)
	require.False(t, lookup.Found)
	require.NoError(t, shared.Set(ctx, key, []byte("x"), SetOptions{}))
	removed, err := shared.Invalidate(ctx, Invalidation{AccountID: "account-1"})
	require.NoError(t, err)
	require.Zero(t, removed)
	require.Equal(t, []string{"get", "set", "invalidate"}, failures)
}

func TestRedisCacheFinishesInvalidationWhenTheRequestEnds(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	client := newTestRedisClient(t, server.Addr(), "shop")
	shared, err := NewRedis(client, testRedisOptions(t))
	require.NoError(t, err)
	key := contractKey("account-1", "content-1", "th", "/home")
	require.NoError(t, shared.Set(context.Background(), key, []byte("x"), SetOptions{}))

	ctx, cancel := context.WithCancel(context.Background())
	client.Commands().(*goredis.Client).AddHook(cancelAfterFirstCommand{cancel: cancel})
	removed, err := shared.Invalidate(ctx, Invalidation{AccountID: "account-1"})
	require.NoError(t, err)
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	require.Equal(t, 1, removed)
}

func TestRedisCacheLeavesNothingBehind(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	clock := &m3Clock{now: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)}
	shared := newTestRedis(t, server.Addr(), "shop", func(options *RedisOptions) { options.Now = clock.Now })
	ctx := context.Background()
	require.NoError(t, shared.Set(ctx, contractKey("account-1", "old", "th", "/old"), []byte("x"), SetOptions{}))
	for _, name := range server.Keys() {
		if name != shared.indexKey {
			require.Equal(t, contractTTL+contractStale, server.TTL(name), name)
		}
	}

	clock.Advance(contractTTL + contractStale)
	server.FastForward(contractTTL + contractStale)
	current := contractKey("account-1", "new", "th", "/new")
	require.NoError(t, shared.Set(ctx, current, []byte("x"), SetOptions{}))
	members, err := server.ZMembers(shared.indexKey)
	require.NoError(t, err)
	require.Equal(t, []string{current.Canonical()}, members)

	_, err = shared.Invalidate(ctx, Invalidation{AccountID: "account-1"})
	require.NoError(t, err)
	require.Empty(t, server.Keys())
}

func TestRedisCacheIgnoresAnUnreadableEntry(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	shared := newTestRedis(t, server.Addr(), "shop", nil)
	ctx, key := context.Background(), contractKey("account-1", "content-1", "th", "/home")
	for _, payload := range []string{"", "short", string(make([]byte, 64))} {
		require.NoError(t, server.Set(shared.entryKey(key.Canonical()), payload))
		lookup, err := shared.Get(ctx, key)
		require.NoError(t, err)
		require.False(t, lookup.Found)
	}
}

func TestNewRedisRejectsIncompleteOptions(t *testing.T) {
	t.Parallel()

	client := newTestRedisClient(t, "127.0.0.1:1", "shop")
	_, err := NewRedis(nil, testRedisOptions(t))
	require.ErrorIs(t, err, ErrInvalidRedisOptions)
	for _, broken := range []func(*RedisOptions){
		func(options *RedisOptions) { options.MaxEntryBytes = 0 },
		func(options *RedisOptions) { options.DefaultTTL = 0 },
		func(options *RedisOptions) { options.DefaultStaleIfError = -1 },
		func(options *RedisOptions) { options.Now = nil },
		func(options *RedisOptions) { options.OnFailure = nil },
	} {
		options := testRedisOptions(t)
		broken(&options)
		_, err := NewRedis(client, options)
		require.ErrorIs(t, err, ErrInvalidRedisOptions)
	}
	var missing *Redis
	_, err = missing.Get(context.Background(), contractKey("a", "c", "th", "/"))
	require.ErrorIs(t, err, ErrInvalidCache)
}

func testRedisOptions(t *testing.T) RedisOptions {
	t.Helper()
	return RedisOptions{
		MaxEntryBytes: contractMaxBytes, DefaultTTL: contractTTL,
		DefaultStaleIfError: contractStale, Now: time.Now,
		OnFailure: func(operation string, err error) { t.Errorf("unexpected %s failure: %v", operation, err) },
	}
}

func newTestRedisClient(t *testing.T, address, app string) *redis.Client {
	t.Helper()
	client, err := redis.NewClient(config.RedisConfig{Enabled: true, Address: address}, app)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func newTestRedis(t *testing.T, address, app string, change func(*RedisOptions)) *Redis {
	t.Helper()
	options := testRedisOptions(t)
	if change != nil {
		change(&options)
	}
	shared, err := NewRedis(newTestRedisClient(t, address, app), options)
	require.NoError(t, err)
	return shared
}

type cancelAfterFirstCommand struct{ cancel context.CancelFunc }

func (hook cancelAfterFirstCommand) DialHook(next goredis.DialHook) goredis.DialHook { return next }

func (hook cancelAfterFirstCommand) ProcessHook(next goredis.ProcessHook) goredis.ProcessHook {
	return func(ctx context.Context, command goredis.Cmder) error {
		err := next(ctx, command)
		hook.cancel()
		return err
	}
}

func (hook cancelAfterFirstCommand) ProcessPipelineHook(next goredis.ProcessPipelineHook) goredis.ProcessPipelineHook {
	return next
}
