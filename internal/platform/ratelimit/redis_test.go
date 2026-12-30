package ratelimit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/korwlik23/go-api-starter/internal/platform/redis"
	"github.com/stretchr/testify/require"
)

func TestRedisCountsOneClientAcrossInstances(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	server.SetTime(contractStart)
	policies := map[string]Policy{"login": {Capacity: 5, Window: time.Minute}}
	var instances []*Redis
	for range 2 {
		instance, err := NewRedis(newTestClient(t, server.Addr(), "shop"), policies)
		require.NoError(t, err)
		instances = append(instances, instance)
	}
	var allowed atomic.Int64
	var group sync.WaitGroup
	for index := range 40 {
		group.Go(func() {
			decision, err := instances[index%2].Allow("login", "client")
			if err == nil && decision.Allowed {
				allowed.Add(1)
			}
		})
	}
	group.Wait()
	require.Equal(t, int64(5), allowed.Load())

	other, err := NewRedis(newTestClient(t, server.Addr(), "blog"), policies)
	require.NoError(t, err)
	decision, err := other.Allow("login", "client")
	require.NoError(t, err)
	require.True(t, decision.Allowed)

	require.Len(t, server.Keys(), 2)
	server.FastForward(time.Minute + time.Second)
	require.Empty(t, server.Keys(), "every key must expire")
}

func TestRedisReportsAnOutage(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	limiter, err := NewRedis(newTestClient(t, server.Addr(), "shop"), contractPolicies())
	require.NoError(t, err)
	server.Close()
	decision, err := limiter.Allow("login", "client")
	require.ErrorIs(t, err, redis.ErrUnavailable)
	require.False(t, decision.Allowed)
}

func TestNewRedisRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	_, err := NewRedis(nil, contractPolicies())
	require.Error(t, err)
	client := newTestClient(t, "127.0.0.1:1", "shop")
	for _, policies := range []map[string]Policy{
		{" ": {Capacity: 1, Window: time.Second}},
		{"login": {Capacity: 0, Window: time.Second}},
		{"login": {Capacity: 1}},
	} {
		_, err = NewRedis(client, policies)
		require.Error(t, err)
	}
}
