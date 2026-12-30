package application

import (
	"context"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

func TestPublishEventGivesEachEventAnIDAndTime(t *testing.T) {
	t.Parallel()

	repository := &outboxFake{}
	publish, err := NewPublishEvent(repository, func() (string, error) { return "event-1", nil }, outboxNow)
	require.NoError(t, err)
	require.NoError(t, publish.Publish(context.Background(), events.Event{
		Name: events.ContentPublished, AccountID: "account", SubjectID: "content",
	}))
	require.Equal(t, []events.Event{{
		ID: "event-1", Name: events.ContentPublished, AccountID: "account", SubjectID: "content",
		Data: map[string]string{}, OccurredAt: outboxNow(),
	}}, repository.appended)

	for _, invalid := range []events.Event{
		{AccountID: "account", SubjectID: "content"},
		{Name: events.ContentPublished, SubjectID: "content"},
		{Name: events.ContentPublished, AccountID: "account"},
	} {
		require.ErrorIs(t, publish.Publish(context.Background(), invalid), events.ErrInvalidEvent)
	}
}

func outboxNow() time.Time { return time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC) }
