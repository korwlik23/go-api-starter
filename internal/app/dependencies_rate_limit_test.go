package app

import (
	"bytes"
	"context"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func rateLimitTestConfig(store string) config.Config {
	policy := config.RateLimitConfig{Capacity: 2, Window: time.Hour}
	cfg := config.Config{}
	cfg.RateLimits.Store = store
	cfg.RateLimits.Baseline, cfg.RateLimits.Login = policy, policy
	cfg.RateLimits.Recovery, cfg.RateLimits.MFA = policy, policy
	cfg.Authentication.AttemptFingerprintKey = strings.Repeat("k", 32)
	return cfg
}

func TestRedisRateLimitIsSharedAndSurvivesAnOutage(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	client, err := buildRedisClient(context.Background(), config.RedisConfig{
		Enabled: true, Address: server.Addr(),
	}, "shop", logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	address := netip.MustParseAddr("203.0.113.7")
	first, err := buildRateLimiting(rateLimitTestConfig("redis"), client, logger)
	require.NoError(t, err)
	second, err := buildRateLimiting(rateLimitTestConfig("redis"), client, logger)
	require.NoError(t, err)
	allow := func(limits rateLimiting) bool {
		decision, err := limits.limiter.Allow("login", limits.clientKey(address))
		require.NoError(t, err)
		return decision.Allowed
	}
	require.True(t, allow(first))
	require.True(t, allow(second))
	require.False(t, allow(first))
	require.False(t, allow(second))
	for _, key := range server.Keys() {
		require.Contains(t, key, "shop:ratelimit:login:")
		require.NotContains(t, key, address.String())
	}
	require.Empty(t, logs.String())

	server.Close()
	require.True(t, allow(first))
	require.True(t, allow(first))
	require.False(t, allow(first))
	require.Equal(t, 1, strings.Count(logs.String(), "redis rate limit unavailable"))
	require.Contains(t, logs.String(), "redis: unavailable")
}

func TestMemoryRateLimitKeepsAPrivateClientKey(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)
	address := netip.MustParseAddr("203.0.113.7")
	first, err := buildRateLimiting(rateLimitTestConfig("memory"), nil, logger)
	require.NoError(t, err)
	second, err := buildRateLimiting(rateLimitTestConfig(""), nil, logger)
	require.NoError(t, err)
	require.NotEqual(t, first.clientKey(address), second.clientKey(address))

	for _, store := range []string{"redis", "file"} {
		_, err = buildRateLimiting(rateLimitTestConfig(store), nil, logger)
		require.Error(t, err)
	}
}
