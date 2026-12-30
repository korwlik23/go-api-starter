package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRateLimitStoreSelection(t *testing.T) {
	t.Parallel()

	cfg := validSecurityConfig()
	for _, store := range []string{"", "memory"} {
		cfg.RateLimits.Store = store
		require.NoError(t, Validate(cfg))
	}
	cfg.RateLimits.Store = "redis"
	require.ErrorContains(t, Validate(cfg), "RATE_LIMIT_STORE")
	require.ErrorContains(t, Validate(cfg), "REDIS_ENABLED")
	cfg.Redis = RedisConfig{Enabled: true, Address: "127.0.0.1:6379", Password: "a-long-enough-redis-password"}
	require.NoError(t, Validate(cfg))
	cfg.RateLimits.Store = "file"
	require.ErrorContains(t, Validate(cfg), "RATE_LIMIT_STORE")
}
