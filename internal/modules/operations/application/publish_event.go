package application

import (
	"context"
	"errors"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/operations/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
)

var ErrInvalidOutbox = errors.New("operations: invalid outbox")

// PublishEvent stores events in the outbox.
type PublishEvent struct {
	outbox ports.OutboxRepository
	newID  func() (string, error)
	now    func() time.Time
}

func NewPublishEvent(
	outbox ports.OutboxRepository,
	newID func() (string, error),
	now func() time.Time,
) (*PublishEvent, error) {
	if outbox == nil || newID == nil || now == nil {
		return nil, ErrInvalidOutbox
	}
	return &PublishEvent{outbox: outbox, newID: newID, now: now}, nil
}

func (publish *PublishEvent) Publish(ctx context.Context, event events.Event) error {
	if event.Name == "" || event.AccountID == "" || event.SubjectID == "" {
		return events.ErrInvalidEvent
	}
	id, err := publish.newID()
	if err != nil {
		return err
	}
	event.ID = id
	// Databases keep microseconds.
	event.OccurredAt = publish.now().UTC().Truncate(time.Microsecond)
	if event.Data == nil {
		event.Data = map[string]string{}
	}
	return publish.outbox.Append(ctx, event)
}

var _ events.Publisher = (*PublishEvent)(nil)
