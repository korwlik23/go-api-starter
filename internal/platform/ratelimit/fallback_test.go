package ratelimit

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type scriptedDecider struct {
	calls int
	err   error
}

func (decider *scriptedDecider) Allow(string, string) (Decision, error) {
	decider.calls++
	return Decision{Allowed: decider.err == nil}, decider.err
}

func TestFallbackKeepsLimitingDuringAnOutage(t *testing.T) {
	t.Parallel()

	clock := newFakeClock(contractStart)
	local, err := NewLimiter(contractPolicies(), Options{Clock: clock.Now, MaxEntriesPerPolicy: 10})
	require.NoError(t, err)
	outage := errors.New("outage")
	primary := &scriptedDecider{}
	var events []error
	limiter, err := NewFallback(primary, local, FallbackOptions{
		Clock: clock.Now, RetryInterval: 5 * time.Second,
		OnChange: func(err error) { events = append(events, err) },
	})
	require.NoError(t, err)
	allow := func() bool {
		decision, err := limiter.Allow("login", "client")
		require.NoError(t, err)
		return decision.Allowed
	}

	require.True(t, allow())
	require.Empty(t, events)

	primary.err = outage
	require.True(t, allow())
	require.True(t, allow())
	require.False(t, allow(), "the local limit still applies")
	require.Equal(t, 2, primary.calls, "a failing primary is not asked on every request")
	require.Equal(t, []error{outage}, events)

	clock.Advance(5 * time.Second)
	allow()
	allow()
	require.Equal(t, 3, primary.calls)
	require.Equal(t, []error{outage}, events, "one outage is reported once")

	primary.err = nil
	clock.Advance(5 * time.Second)
	require.True(t, allow())
	require.True(t, allow())
	require.Equal(t, 5, primary.calls)
	require.Equal(t, []error{outage, nil}, events)
}

func TestNewFallbackRejectsMissingDependencies(t *testing.T) {
	t.Parallel()

	_, err := NewFallback(nil, nil, FallbackOptions{})
	require.Error(t, err)
}
