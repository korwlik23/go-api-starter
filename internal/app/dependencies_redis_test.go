package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/httpserver"
	"github.com/stretchr/testify/require"
)

func TestDisabledRedisBuildsNothing(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	client, err := buildRedisClient(
		context.Background(),
		config.RedisConfig{Address: "127.0.0.1:1"},
		"app",
		slog.New(slog.NewJSONHandler(&logs, nil)),
	)
	require.NoError(t, err)
	require.Nil(t, client)
	require.Empty(t, logs.String())
}

func TestUnreachableRedisWarnsButDoesNotStopStartup(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	server.RequireAuth("right")
	var logs bytes.Buffer
	client, err := buildRedisClient(
		context.Background(),
		config.RedisConfig{Enabled: true, Address: server.Addr(), Password: "wrong-secret"},
		"app",
		slog.New(slog.NewJSONHandler(&logs, nil)),
	)
	require.NoError(t, err)
	require.NotNil(t, client)
	t.Cleanup(func() { _ = client.Close() })
	require.Contains(t, logs.String(), "redis: authentication rejected")
	require.NotContains(t, logs.String(), "wrong-secret")
}

func TestRedisOutageAffectsReadinessOnlyWhenRequired(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	var logs bytes.Buffer
	client, err := buildRedisClient(
		context.Background(),
		config.RedisConfig{Enabled: true, Address: server.Addr()},
		"app",
		slog.New(slog.NewJSONHandler(&logs, nil)),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	require.Empty(t, logs.String())

	ready := func(required bool) bool {
		return httpserver.Readiness{
			Timeout: 5 * time.Second,
			Probes:  []httpserver.Probe{redisProbe(client, required)},
		}.Ready(context.Background())
	}
	require.True(t, ready(true))
	require.True(t, ready(false))

	server.Close()
	require.False(t, ready(true))
	require.True(t, ready(false))
}

func TestCloseAllRunsEveryCloserInOrder(t *testing.T) {
	t.Parallel()

	var order []string
	first, second := errors.New("first"), errors.New("second")
	err := closeAll(
		func() error { order = append(order, "redis"); return first },
		func() error { order = append(order, "database"); return second },
	)()
	require.Equal(t, []string{"redis", "database"}, order)
	require.ErrorIs(t, err, first)
	require.ErrorIs(t, err, second)
}
