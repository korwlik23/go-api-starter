package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCacheStoreSelection(t *testing.T) {
	t.Parallel()

	for _, store := range []string{"", "memory"} {
		require.NoError(t, validateCacheConfig(CacheConfig{Store: store}, RedisConfig{}))
	}
	require.NoError(t, validateCacheConfig(CacheConfig{Store: "redis"}, RedisConfig{Enabled: true}))
	require.ErrorContains(t, validateCacheConfig(CacheConfig{Store: "redis"}, RedisConfig{}), "REDIS_ENABLED")
	for _, unknown := range []string{"Redis", "file"} {
		require.ErrorContains(t, validateCacheConfig(CacheConfig{Store: unknown}, RedisConfig{Enabled: true}), "CACHE_STORE")
	}

	cfg := validSecurityConfig()
	cfg.Cache.Store = "redis"
	require.ErrorContains(t, Validate(cfg), "CACHE_STORE")
}
