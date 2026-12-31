package application

import (
	"context"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
)

const (
	DefaultDeliveryLimit = 50
	MaximumDeliveryLimit = 100
)

// ListDeliveries reads the delivery log of one endpoint, newest first.
type ListDeliveries struct {
	endpoints  ports.EndpointRepository
	deliveries ports.DeliveryRepository
}

func NewListDeliveries(endpoints ports.EndpointRepository, deliveries ports.DeliveryRepository) (*ListDeliveries, error) {
	if endpoints == nil || deliveries == nil {
		return nil, ErrInvalidDependencies
	}
	return &ListDeliveries{endpoints: endpoints, deliveries: deliveries}, nil
}

func (list *ListDeliveries) Execute(ctx context.Context, endpointID string, limit int) ([]domain.Delivery, error) {
	if limit < 1 || limit > MaximumDeliveryLimit {
		return nil, ErrInvalidRequest
	}
	if _, err := list.endpoints.Find(ctx, endpointID); err != nil {
		return nil, err
	}
	return list.deliveries.ListRecent(ctx, endpointID, limit)
}
