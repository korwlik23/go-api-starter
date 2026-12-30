package ports

import (
	"context"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/events"
)

// ClaimedEvent is an event one dispatcher holds until its lease ends.
type ClaimedEvent struct {
	Event    events.Event
	Attempts int
}

type OutboxFailure struct {
	EventID  string
	Attempts int
	Reason   string
	// RetryAt is nil when the event is given up.
	RetryAt *time.Time
	At      time.Time
}

type OutboxRepository interface {
	Append(context.Context, events.Event) error
	// ClaimNext leases one due event. An event whose dispatcher stopped is due
	// again when the lease ends. It returns nil when nothing is due.
	ClaimNext(ctx context.Context, now, leaseUntil time.Time) (*ClaimedEvent, error)
	Complete(ctx context.Context, eventID string, attempts int, at time.Time) error
	Fail(context.Context, OutboxFailure) error
	DeleteCompletedBefore(context.Context, time.Time) error
}
