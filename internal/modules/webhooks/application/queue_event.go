package application

import (
	"context"
	"slices"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
)

// QueueEvent stores a delivery for every endpoint that wants an event. It sends
// nothing itself, so a slow receiver cannot hold up other subscribers.
type QueueEvent struct {
	endpoints  ports.EndpointRepository
	deliveries ports.DeliveryRepository
	newID      func() (string, error)
	now        func() time.Time
}

func NewQueueEvent(
	endpoints ports.EndpointRepository, deliveries ports.DeliveryRepository, newID func() (string, error), now func() time.Time,
) (*QueueEvent, error) {
	if endpoints == nil || deliveries == nil || newID == nil || now == nil {
		return nil, ErrInvalidDependencies
	}
	return &QueueEvent{endpoints: endpoints, deliveries: deliveries, newID: newID, now: now}, nil
}

func (*QueueEvent) ID() string { return "webhooks.queue" }

func (*QueueEvent) Handles(name string) bool { return slices.Contains(domain.EventTypes(), name) }

func (queue *QueueEvent) Handle(ctx context.Context, event events.Event) error {
	endpoints, err := queue.endpoints.List(ctx)
	if err != nil {
		return err
	}
	body, err := encodePayload(event)
	if err != nil {
		return err
	}
	now := queue.now().UTC()
	var deliveries []domain.Delivery
	for _, endpoint := range endpoints {
		if !endpoint.Wants(event.Name) {
			continue
		}
		id, err := queue.newID()
		if err != nil {
			return err
		}
		deliveries = append(deliveries, newDelivery(id, endpoint.ID, event.ID, event.Name, body, now))
	}
	if len(deliveries) == 0 {
		return nil
	}
	return queue.deliveries.Enqueue(ctx, deliveries)
}

func newDelivery(id, endpointID, eventID, eventType string, body []byte, now time.Time) domain.Delivery {
	return domain.Delivery{
		ID: id, EndpointID: endpointID, EventID: eventID, EventType: eventType, Payload: body,
		State: domain.DeliveryPending, NextAttemptAt: now, CreatedAt: now, UpdatedAt: now,
	}
}

var _ events.Subscriber = (*QueueEvent)(nil)
