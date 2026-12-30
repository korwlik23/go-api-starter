package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/operations/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

type outboxFake struct {
	appended  []events.Event
	due       []ports.ClaimedEvent
	completed []string
	failed    []ports.OutboxFailure
	purged    time.Time
	lease     time.Duration
}

func (fake *outboxFake) Append(_ context.Context, event events.Event) error {
	fake.appended = append(fake.appended, event)
	return nil
}

func (fake *outboxFake) ClaimNext(_ context.Context, now, leaseUntil time.Time) (*ports.ClaimedEvent, error) {
	fake.lease = leaseUntil.Sub(now)
	if len(fake.due) == 0 {
		return nil, nil
	}
	next := fake.due[0]
	fake.due = fake.due[1:]
	return &next, nil
}

func (fake *outboxFake) Complete(ctx context.Context, id string, _ int, _ time.Time) error {
	fake.completed = append(fake.completed, id)
	return ctx.Err()
}

func (fake *outboxFake) Fail(_ context.Context, failure ports.OutboxFailure) error {
	fake.failed = append(fake.failed, failure)
	return nil
}

func (fake *outboxFake) DeleteCompletedBefore(_ context.Context, before time.Time) error {
	fake.purged = before
	return nil
}

type subscriberFake struct {
	id     string
	only   string
	handle func(context.Context, events.Event) error
	seen   []string
}

func (fake *subscriberFake) ID() string               { return fake.id }
func (fake *subscriberFake) Handles(name string) bool { return fake.only == "" || fake.only == name }
func (fake *subscriberFake) Handle(ctx context.Context, event events.Event) error {
	fake.seen = append(fake.seen, event.ID)
	if fake.handle == nil {
		return nil
	}
	return fake.handle(ctx, event)
}

func claimed(id, name string, attempts int) ports.ClaimedEvent {
	return ports.ClaimedEvent{Event: events.Event{ID: id, Name: name}, Attempts: attempts}
}

func TestDispatchSendsEachEventToTheSubscribersThatWantIt(t *testing.T) {
	t.Parallel()

	repository := &outboxFake{due: []ports.ClaimedEvent{
		claimed("a", events.ContentPublished, 1), claimed("b", events.MediaFinalized, 1),
	}}
	all, media := &subscriberFake{id: "all"}, &subscriberFake{id: "media", only: events.MediaFinalized}
	dispatch, err := NewDispatchEvents(repository, outboxNow, all, media)
	require.NoError(t, err)
	require.NoError(t, dispatch.Run(context.Background()))
	require.Equal(t, []string{"a", "b"}, all.seen)
	require.Equal(t, []string{"b"}, media.seen)
	require.Equal(t, []string{"a", "b"}, repository.completed)
	require.Empty(t, repository.failed)
	require.Greater(t, repository.lease, subscriberTimeout*2, "the lease must outlast every subscriber")
	require.Equal(t, outboxNow().Add(-completedRetention), repository.purged)
}

func TestDispatchRetriesLaterThenGivesUp(t *testing.T) {
	t.Parallel()

	repository := &outboxFake{due: []ports.ClaimedEvent{
		claimed("first", events.ContentPublished, 1), claimed("third", events.ContentPublished, 3),
		claimed("last", events.ContentPublished, maximumDeliveryAttempts),
	}}
	broken := &subscriberFake{id: "broken", handle: func(context.Context, events.Event) error { return errors.New("offline") }}
	healthy := &subscriberFake{id: "healthy"}
	dispatch, err := NewDispatchEvents(repository, outboxNow, broken, healthy)
	require.NoError(t, err)
	require.ErrorIs(t, dispatch.Run(context.Background()), ErrEventAbandoned)

	require.Empty(t, repository.completed)
	require.Len(t, repository.failed, 3)
	require.Equal(t, outboxNow().Add(time.Minute), *repository.failed[0].RetryAt)
	require.Equal(t, outboxNow().Add(4*time.Minute), *repository.failed[1].RetryAt)
	require.Nil(t, repository.failed[2].RetryAt)
	require.Equal(t, "broken: offline", repository.failed[0].Reason)
	require.Len(t, healthy.seen, 3, "one broken subscriber does not stop the others")
}

func TestDispatchSurvivesAPanicAndBoundsEachSubscriber(t *testing.T) {
	t.Parallel()

	repository := &outboxFake{due: []ports.ClaimedEvent{claimed("a", events.ContentPublished, 1)}}
	dispatch, err := NewDispatchEvents(repository, outboxNow, &subscriberFake{id: "wild", handle: func(ctx context.Context, _ events.Event) error {
		_, bounded := ctx.Deadline()
		require.True(t, bounded)
		panic("boom")
	}})
	require.NoError(t, err)
	require.NoError(t, dispatch.Run(context.Background()))
	require.Equal(t, "wild: subscriber panicked", repository.failed[0].Reason)
}

func TestDispatchStopsBetweenEventsOnShutdownAndKeepsTheFinishedOne(t *testing.T) {
	t.Parallel()

	ctx, stop := context.WithCancel(context.Background())
	repository := &outboxFake{due: []ports.ClaimedEvent{
		claimed("a", events.ContentPublished, 1), claimed("b", events.ContentPublished, 1),
	}}
	dispatch, err := NewDispatchEvents(repository, outboxNow, &subscriberFake{id: "s", handle: func(context.Context, events.Event) error {
		stop()
		return nil
	}})
	require.NoError(t, err)
	require.NoError(t, dispatch.Run(ctx))
	require.Equal(t, []string{"a"}, repository.completed)
	require.Len(t, repository.due, 1)
}

func TestDispatchRejectsSubscribersItCannotTellApart(t *testing.T) {
	t.Parallel()

	_, err := NewDispatchEvents(&outboxFake{}, outboxNow, &subscriberFake{id: "same"}, &subscriberFake{id: "same"})
	require.ErrorIs(t, err, ErrInvalidOutbox)
}
