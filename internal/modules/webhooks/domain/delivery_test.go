package domain

import (
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

func TestDeliveryRetriesWithGrowingDelaysThenGivesUp(t *testing.T) {
	t.Parallel()

	now := time.Unix(1000, 0).UTC()
	delivery := Delivery{EventType: events.ContentPublished, State: DeliveryPending}
	var delays []time.Duration
	for attempt := 1; attempt <= MaximumAttempts; attempt++ {
		delivery.Attempts = attempt
		after := delivery.After(Outcome{StatusCode: 500, Failure: FailureStatus, At: now})
		if attempt == MaximumAttempts {
			require.Equal(t, DeliveryFailed, after.State)
			break
		}
		require.Equal(t, DeliveryPending, after.State)
		delays = append(delays, after.NextAttemptAt.Sub(now))
	}
	require.Equal(t, time.Minute, delays[0])
	require.Equal(t, 2*time.Minute, delays[1])
	require.Equal(t, 256*time.Minute, delays[len(delays)-1])
}

func TestDeliveryOutcomes(t *testing.T) {
	t.Parallel()

	delivery := Delivery{EventType: events.ContentPublished, State: DeliveryPending, Attempts: 1}
	require.Equal(t, DeliverySucceeded, delivery.After(Outcome{StatusCode: 204}).State)

	delivery.EventType = TestEvent
	require.Equal(t, DeliveryFailed, delivery.After(Outcome{Failure: FailureTimeout}).State, "a test is sent once")
}
