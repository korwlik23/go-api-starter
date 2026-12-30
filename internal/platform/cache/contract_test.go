package cache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/require"
)

// cacheFixture is one adapter under the shared contract. advance moves every
// clock the adapter depends on.
type cacheFixture struct {
	cache   Cache
	advance func(time.Duration)
	metrics *m3Metrics
}

const (
	contractMaxBytes = 64
	contractTTL      = time.Minute
	contractStale    = 2 * time.Minute
)

func contractFixtures(t *testing.T) map[string]cacheFixture {
	t.Helper()
	start := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	memoryClock, memoryMetrics := &m3Clock{now: start}, &m3Metrics{}
	memory, err := NewMemory(MemoryOptions{
		MaxEntries: 16, MaxBytes: contractMaxBytes, DefaultTTL: contractTTL,
		DefaultStaleIfError: contractStale, Now: memoryClock.Now, Metrics: memoryMetrics,
	})
	require.NoError(t, err)

	server := miniredis.RunT(t)
	redisClock, redisMetrics := &m3Clock{now: start}, &m3Metrics{}
	shared := newTestRedis(t, server.Addr(), "contract", func(options *RedisOptions) {
		options.Now, options.Metrics = redisClock.Now, redisMetrics
	})
	return map[string]cacheFixture{
		"memory": {cache: memory, advance: memoryClock.Advance, metrics: memoryMetrics},
		"redis": {cache: shared, metrics: redisMetrics, advance: func(delta time.Duration) {
			redisClock.Advance(delta)
			server.FastForward(delta)
		}},
	}
}

func forEachCache(t *testing.T, run func(*testing.T, cacheFixture)) {
	t.Helper()
	for name, fixture := range contractFixtures(t) {
		t.Run(name, func(t *testing.T) { run(t, fixture) })
	}
}

func contractKey(account, content, locale, path string) Key {
	return Key{
		Version: 1, Namespace: "publishing.content", AccountID: account,
		ContentID: content, Locale: locale, Path: path,
	}
}

func TestCacheContractFreshStaleAndExpired(t *testing.T) {
	t.Parallel()

	forEachCache(t, func(t *testing.T, fixture cacheFixture) {
		ctx, key := context.Background(), contractKey("account-1", "content-1", "th", "/home")
		start := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

		lookup, err := fixture.cache.Get(ctx, key)
		require.NoError(t, err)
		require.Equal(t, Lookup{}, lookup)

		require.NoError(t, fixture.cache.Set(ctx, key, []byte("one\x00\xff"), SetOptions{}))
		lookup, err = fixture.cache.Get(ctx, key)
		require.NoError(t, err)
		require.Equal(t, Lookup{
			Found: true, Value: []byte("one\x00\xff"), StoredAt: start,
			ExpiresAt: start.Add(contractTTL), StaleUntil: start.Add(contractTTL + contractStale),
		}, lookup)

		fixture.advance(contractTTL)
		lookup, err = fixture.cache.Get(ctx, key)
		require.NoError(t, err)
		require.True(t, lookup.Found)
		require.True(t, lookup.Stale)

		fixture.advance(contractStale)
		lookup, err = fixture.cache.Get(ctx, key)
		require.NoError(t, err)
		require.False(t, lookup.Found)

		require.Equal(t, 1, fixture.metrics.Count(metricHit))
		require.Equal(t, 1, fixture.metrics.Count(metricStale))
		require.Equal(t, 2, fixture.metrics.Count(metricMiss))
	})
}

func TestCacheContractSetReplacesAndHonorsOptions(t *testing.T) {
	t.Parallel()

	forEachCache(t, func(t *testing.T, fixture cacheFixture) {
		ctx, key := context.Background(), contractKey("account-1", "content-1", "th", "/home")
		require.NoError(t, fixture.cache.Set(ctx, key, []byte("old"), SetOptions{}))
		require.NoError(t, fixture.cache.Set(ctx, key, []byte("new"), SetOptions{
			TTL: time.Second, StaleIfError: time.Second,
		}))
		lookup, err := fixture.cache.Get(ctx, key)
		require.NoError(t, err)
		require.Equal(t, []byte("new"), lookup.Value)

		fixture.advance(2 * time.Second)
		lookup, err = fixture.cache.Get(ctx, key)
		require.NoError(t, err)
		require.False(t, lookup.Found)
	})
}

func TestCacheContractInvalidatesOnlyMatchingEntries(t *testing.T) {
	t.Parallel()

	home := contractKey("account-1", "content-1", "th", "/home")
	about := contractKey("account-1", "content-2", "th", "/about")
	english := contractKey("account-1", "content-1", "en", "/home")
	other := contractKey("account-2", "content-1", "th", "/home")
	hostile := contractKey("account-1:content-1", "*", "th", "/home:th")
	all := []Key{home, about, english, other, hostile}
	for _, test := range []struct {
		name     string
		selector Invalidation
		removed  []Key
	}{
		{"content", Invalidation{AccountID: "account-1", ContentID: "content-1"}, []Key{home, english}},
		{"path and locale", Invalidation{AccountID: "account-1", Path: "/home", Locale: "th"}, []Key{home}},
		{"account", Invalidation{Namespace: "publishing.content", AccountID: "account-1"}, []Key{home, about, english}},
		{"namespace", Invalidation{Namespace: "publishing.content"}, all},
		{"literal star", Invalidation{ContentID: "*"}, []Key{hostile}},
		{"nothing", Invalidation{Namespace: "navigation.menu"}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			forEachCache(t, func(t *testing.T, fixture cacheFixture) {
				ctx := context.Background()
				for _, key := range all {
					require.NoError(t, fixture.cache.Set(ctx, key, []byte("x"), SetOptions{}))
				}
				removed, err := fixture.cache.Invalidate(ctx, test.selector)
				require.NoError(t, err)
				require.Equal(t, len(test.removed), removed)
				for _, key := range all {
					lookup, err := fixture.cache.Get(ctx, key)
					require.NoError(t, err)
					require.Equal(t, !test.selector.Matches(key), lookup.Found, key)
				}
			})
		})
	}
}

func TestCacheContractRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	forEachCache(t, func(t *testing.T, fixture cacheFixture) {
		ctx, key := context.Background(), contractKey("account-1", "content-1", "th", "/home")
		_, err := fixture.cache.Get(ctx, Key{})
		require.ErrorIs(t, err, ErrInvalidCacheKey)
		require.ErrorIs(t, fixture.cache.Set(ctx, Key{}, []byte("x"), SetOptions{}), ErrInvalidCacheKey)
		require.ErrorIs(t, fixture.cache.Set(ctx, key, nil, SetOptions{}), ErrInvalidCacheOptions)
		require.ErrorIs(t, fixture.cache.Set(ctx, key, []byte("x"), SetOptions{StaleIfError: -1}), ErrInvalidCacheOptions)
		require.ErrorIs(t, fixture.cache.Set(ctx, key, make([]byte, contractMaxBytes+1), SetOptions{}), ErrCacheEntryTooLarge)
		_, err = fixture.cache.Invalidate(ctx, Invalidation{})
		require.ErrorIs(t, err, ErrInvalidCacheInvalidation)

		canceled, cancel := context.WithCancel(ctx)
		cancel()
		_, err = fixture.cache.Get(canceled, key)
		require.ErrorIs(t, err, context.Canceled)
		require.ErrorIs(t, fixture.cache.Set(canceled, key, []byte("x"), SetOptions{}), context.Canceled)
		_, err = fixture.cache.Invalidate(canceled, Invalidation{AccountID: "account-1"})
		require.ErrorIs(t, err, context.Canceled)
	})
}
