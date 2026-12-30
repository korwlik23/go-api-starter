package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/korwlik23/go-api-starter/internal/modules/operations/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
)

const (
	eventsPerRun            = 100
	subscriberTimeout       = 30 * time.Second
	maximumDeliveryAttempts = 10
	maximumRetryDoublings   = 6
	completedRetention      = 7 * 24 * time.Hour
	maximumReasonLength     = 500
)

// ErrEventAbandoned reports an event that failed too often. It stays in the
// outbox as failed.
var ErrEventAbandoned = errors.New("operations: event abandoned")

// DispatchEvents delivers committed events to subscribers, at least once each.
// Several API instances may run it at the same time.
type DispatchEvents struct {
	outbox      ports.OutboxRepository
	now         func() time.Time
	subscribers []events.Subscriber
	lease       time.Duration
}

func NewDispatchEvents(
	outbox ports.OutboxRepository,
	now func() time.Time,
	subscribers ...events.Subscriber,
) (*DispatchEvents, error) {
	if outbox == nil || now == nil {
		return nil, ErrInvalidOutbox
	}
	seen := make(map[string]bool, len(subscribers))
	for _, subscriber := range subscribers {
		if subscriber == nil || subscriber.ID() == "" || seen[subscriber.ID()] {
			return nil, ErrInvalidOutbox
		}
		seen[subscriber.ID()] = true
	}
	return &DispatchEvents{
		outbox: outbox, now: now, subscribers: subscribers,
		lease: time.Minute + time.Duration(len(subscribers))*subscriberTimeout,
	}, nil
}

func (*DispatchEvents) ID() string { return "operations.outbox.dispatch" }

// Run delivers what is due. It finishes the current event on shutdown.
func (dispatch *DispatchEvents) Run(ctx context.Context) error {
	var abandoned error
	for range eventsPerRun {
		if ctx.Err() != nil {
			return abandoned
		}
		now := dispatch.now().UTC()
		claimed, err := dispatch.outbox.ClaimNext(ctx, now, now.Add(dispatch.lease))
		if err != nil {
			return errors.Join(abandoned, err)
		}
		if claimed == nil {
			return errors.Join(abandoned, dispatch.outbox.DeleteCompletedBefore(ctx, now.Add(-completedRetention)))
		}
		gaveUp, err := dispatch.deliver(ctx, *claimed)
		if err != nil {
			return errors.Join(abandoned, err)
		}
		if gaveUp {
			abandoned = errors.Join(abandoned, fmt.Errorf("%w: %s %s", ErrEventAbandoned, claimed.Event.Name, claimed.Event.ID))
		}
	}
	return abandoned
}

func (dispatch *DispatchEvents) deliver(ctx context.Context, claimed ports.ClaimedEvent) (gaveUp bool, err error) {
	var failure error
	for _, subscriber := range dispatch.subscribers {
		if subscriber.Handles(claimed.Event.Name) {
			failure = errors.Join(failure, notify(ctx, subscriber, claimed.Event))
		}
	}
	// The outcome is stored even when shutdown started during delivery.
	stored, cancel := context.WithTimeout(context.WithoutCancel(ctx), subscriberTimeout)
	defer cancel()
	now := dispatch.now().UTC()
	if failure == nil {
		return false, dispatch.outbox.Complete(stored, claimed.Event.ID, claimed.Attempts, now)
	}
	result := ports.OutboxFailure{
		EventID: claimed.Event.ID, Attempts: claimed.Attempts, Reason: failureReason(failure), At: now,
	}
	if claimed.Attempts < maximumDeliveryAttempts {
		retryAt := now.Add(retryDelay(claimed.Attempts))
		result.RetryAt = &retryAt
	}
	return result.RetryAt == nil, dispatch.outbox.Fail(stored, result)
}

func notify(ctx context.Context, subscriber events.Subscriber, event events.Event) (err error) {
	bounded, cancel := context.WithTimeout(ctx, subscriberTimeout)
	defer cancel()
	defer func() {
		if recover() != nil {
			err = fmt.Errorf("%s: subscriber panicked", subscriber.ID())
		}
	}()
	if err := subscriber.Handle(bounded, event); err != nil {
		return fmt.Errorf("%s: %w", subscriber.ID(), err)
	}
	return nil
}

// retryDelay doubles from one minute to about an hour.
func retryDelay(attempts int) time.Duration {
	doublings := min(max(attempts-1, 0), maximumRetryDoublings)
	return time.Minute << doublings
}

func failureReason(err error) string {
	reason := []rune(strings.ToValidUTF8(strings.Map(func(char rune) rune {
		if unicode.IsControl(char) {
			return ' '
		}
		return char
	}, err.Error()), ""))
	return string(reason[:min(len(reason), maximumReasonLength)])
}
