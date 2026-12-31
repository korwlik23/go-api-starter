package application

import (
	"context"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

func TestAnEventIsQueuedOncePerInterestedEndpoint(t *testing.T) {
	t.Parallel()

	endpoints := &memoryEndpoints{items: []domain.Endpoint{
		storedEndpoint(t, "wants"),
		storedEndpoint(t, "off", func(v *domain.Values) { v.Enabled = false }),
		storedEndpoint(t, "other", func(v *domain.Values) { v.Events = []string{events.AccountCreated} }),
	}}
	deliveries := &memoryDeliveries{}
	queue, err := NewQueueEvent(endpoints, deliveries, sequentialIDs(), func() time.Time { return testNow })
	require.NoError(t, err)
	require.True(t, queue.Handles(events.ContentPublished))
	require.False(t, queue.Handles("content.exploded"))

	event := events.Event{
		ID: "event-1", Name: events.ContentPublished, AccountID: "account", SubjectID: "content",
		Data: map[string]string{"locale_id": "th"}, OccurredAt: testNow.Add(-time.Minute),
	}
	require.NoError(t, queue.Handle(context.Background(), event))
	require.NoError(t, queue.Handle(context.Background(), event), "events arrive at least once")
	require.Len(t, deliveries.items, 1)
	queued := deliveries.items[0]
	require.Equal(t, "wants", queued.EndpointID)
	require.Equal(t, "event-1", queued.EventID)
	require.Equal(t, domain.DeliveryPending, queued.State)
	require.Equal(t, testNow, queued.NextAttemptAt)
	require.JSONEq(t, `{"id":"event-1","type":"content.published","timestamp":"2023-11-14T22:12:20Z",
		"account_id":"account","subject_id":"content","data":{"locale_id":"th"}}`, string(queued.Payload))
}

func TestATestEventGoesToOneEnabledEndpoint(t *testing.T) {
	t.Parallel()

	endpoints := &memoryEndpoints{items: []domain.Endpoint{
		storedEndpoint(t, "on"), storedEndpoint(t, "off", func(v *domain.Values) { v.Enabled = false }),
	}}
	deliveries := &memoryDeliveries{}
	queue, err := NewQueueTestEvent(endpoints, deliveries, sequentialIDs(), func() time.Time { return testNow })
	require.NoError(t, err)

	delivery, err := queue.Execute(context.Background(), "on")
	require.NoError(t, err)
	require.Equal(t, domain.TestEvent, delivery.EventType)
	require.Equal(t, []domain.Delivery{delivery}, deliveries.items)
	require.Contains(t, string(delivery.Payload), `"type":"webhook.test"`)
	_, err = queue.Execute(context.Background(), "off")
	require.ErrorIs(t, err, ErrEndpointDisabled)
	_, err = queue.Execute(context.Background(), "missing")
	require.ErrorIs(t, err, ports.ErrNotFound)
}
