package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSessionStoreSelection(t *testing.T) {
	t.Parallel()

	cfg := validSecurityConfig()
	for _, store := range []string{"", "database"} {
		cfg.Session.Store = store
		require.NoError(t, Validate(cfg))
	}
	cfg.Session.Store = "redis"
	require.ErrorContains(t, Validate(cfg), "SESSION_STORE")
	require.ErrorContains(t, Validate(cfg), "REDIS_ENABLED")
	cfg.Redis = RedisConfig{Enabled: true, Address: "127.0.0.1:6379", Password: "a-long-enough-redis-password"}
	require.NoError(t, Validate(cfg))
	cfg.Session.Store = "memory"
	require.ErrorContains(t, Validate(cfg), "SESSION_STORE")
}
