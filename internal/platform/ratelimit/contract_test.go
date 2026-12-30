package ratelimit

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/redis"
	"github.com/stretchr/testify/require"
)

var contractStart = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

func contractPolicies() map[string]Policy {
	return map[string]Policy{
		"baseline": {Capacity: 7, Window: time.Minute},
		"login":    {Capacity: 2, Window: 10 * time.Second},
	}
}

func newTestClient(t *testing.T, address, app string) *redis.Client {
	t.Helper()
	client, err := redis.NewClient(config.RedisConfig{Enabled: true, Address: address}, app)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestDeciderContract(t *testing.T) {
	t.Parallel()

	clock := newFakeClock(contractStart)
	memory, err := NewLimiter(contractPolicies(), Options{Clock: clock.Now, MaxEntriesPerPolicy: 10})
	require.NoError(t, err)
	server := miniredis.RunT(t)
	server.SetTime(contractStart)
	redisNow := contractStart
	shared, err := NewRedis(newTestClient(t, server.Addr(), "shop"), contractPolicies())
	require.NoError(t, err)

	for name, fixture := range map[string]struct {
		limiter Decider
		advance func(time.Duration)
	}{
		"memory": {memory, clock.Advance},
		"redis": {shared, func(delta time.Duration) {
			redisNow = redisNow.Add(delta)
			server.SetTime(redisNow)
			server.FastForward(delta)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			allow := func(policy, client string) Decision {
				decision, err := fixture.limiter.Allow(policy, client)
				require.NoError(t, err)
				return decision
			}
			for range 2 {
				require.Equal(t, Decision{Allowed: true}, allow("login", "one"))
			}
			require.Equal(t, Decision{Reason: DenialRateExceeded, RetryAfter: 5 * time.Second}, allow("login", "one"))
			require.True(t, allow("login", "two").Allowed)
			for range 7 {
				require.True(t, allow("baseline", "one").Allowed)
			}
			require.False(t, allow("baseline", "one").Allowed)

			fixture.advance(4 * time.Second)
			require.Equal(t, time.Second, allow("login", "one").RetryAfter)
			fixture.advance(time.Second)
			require.True(t, allow("login", "one").Allowed)
			require.False(t, allow("login", "one").Allowed)

			fixture.advance(time.Hour)
			for range 2 {
				require.True(t, allow("login", "one").Allowed)
			}
			require.False(t, allow("login", "one").Allowed)

			_, err := fixture.limiter.Allow("missing", "one")
			require.Error(t, err)
			_, err = fixture.limiter.Allow("login", "")
			require.Error(t, err)
		})
	}
}
