package application

import (
	"context"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
)

// QueueTestEvent sends a harmless event to one endpoint the same way real events
// are sent, so the result says whether real ones will arrive.
type QueueTestEvent struct {
	endpoints  ports.EndpointRepository
	deliveries ports.DeliveryRepository
	newID      func() (string, error)
	now        func() time.Time
}

func NewQueueTestEvent(
	endpoints ports.EndpointRepository, deliveries ports.DeliveryRepository, newID func() (string, error), now func() time.Time,
) (*QueueTestEvent, error) {
	if endpoints == nil || deliveries == nil || newID == nil || now == nil {
		return nil, ErrInvalidDependencies
	}
	return &QueueTestEvent{endpoints: endpoints, deliveries: deliveries, newID: newID, now: now}, nil
}

func (queue *QueueTestEvent) Execute(ctx context.Context, endpointID string) (domain.Delivery, error) {
	endpoint, err := queue.endpoints.Find(ctx, endpointID)
	if err != nil {
		return domain.Delivery{}, err
	}
	if !endpoint.Enabled {
		return domain.Delivery{}, ErrEndpointDisabled
	}
	id, err := queue.newID()
	if err != nil {
		return domain.Delivery{}, err
	}
	now := queue.now().UTC()
	body, err := encodePayload(events.Event{ID: id, Name: domain.TestEvent, OccurredAt: now})
	if err != nil {
		return domain.Delivery{}, err
	}
	delivery := newDelivery(id, endpoint.ID, id, domain.TestEvent, body, now)
	return delivery, queue.deliveries.Enqueue(ctx, []domain.Delivery{delivery})
}
