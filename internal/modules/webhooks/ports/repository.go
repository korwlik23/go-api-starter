package ports

import (
	"context"
	"errors"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
)

var ErrNotFound = errors.New("webhooks: endpoint not found")

type EndpointRepository interface {
	// List returns every endpoint, oldest first.
	List(context.Context) ([]domain.Endpoint, error)
	Find(ctx context.Context, id string) (domain.Endpoint, error)
	Create(context.Context, domain.Endpoint) error
	// Update writes the endpoint only while the stored version is still
	// expectedVersion, and reports domain.ErrVersionConflict otherwise.
	Update(ctx context.Context, endpoint domain.Endpoint, expectedVersion int64) error
	// Delete also removes the deliveries of the endpoint.
	Delete(ctx context.Context, id string) error
	RecordSuccess(ctx context.Context, id string) error
	// RecordGivenUp counts a delivery that was given up. It turns the endpoint
	// off at the limit and then reports true, once.
	RecordGivenUp(ctx context.Context, id string, limit int, at time.Time) (bool, error)
}

type DeliveryRepository interface {
	// Enqueue stores deliveries. An event the endpoint already has is skipped.
	Enqueue(context.Context, []domain.Delivery) error
	// ListRecent returns the newest deliveries of an endpoint, without payloads.
	ListRecent(ctx context.Context, endpointID string, limit int) ([]domain.Delivery, error)
	// ClaimDue leases due deliveries of enabled endpoints and counts an attempt
	// for each. A delivery whose sender stopped is due again when the lease ends.
	ClaimDue(ctx context.Context, now, leaseUntil time.Time, limit int) ([]domain.Delivery, error)
	// Finish stores the outcome of the claimed attempt. It reports false when
	// another sender has taken the delivery over or it was deleted.
	Finish(context.Context, domain.Delivery) (bool, error)
	DeleteCreatedBefore(context.Context, time.Time) error
}
