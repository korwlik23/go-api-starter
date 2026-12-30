package application

import (
	"context"
	"testing"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

type publisherFake struct{ published []events.Event }

func (fake *publisherFake) Publish(_ context.Context, event events.Event) error {
	fake.published = append(fake.published, event)
	return nil
}

func TestStatusChangesPublishOnlyWhatThePublicCanSee(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		from, to publishingdomain.Status
		want     string
	}{
		{publishingdomain.StatusReview, publishingdomain.StatusPublished, events.ContentPublished},
		{publishingdomain.StatusScheduled, publishingdomain.StatusPublished, events.ContentPublished},
		{publishingdomain.StatusPublished, publishingdomain.StatusPublished, events.ContentPublished},
		{publishingdomain.StatusPublished, publishingdomain.StatusArchived, events.ContentUnpublished},
		{publishingdomain.StatusPublished, publishingdomain.StatusDraft, events.ContentUnpublished},
		{publishingdomain.StatusDraft, publishingdomain.StatusReview, ""},
		{publishingdomain.StatusDraft, publishingdomain.StatusDraft, ""},
	} {
		publisher := &publisherFake{}
		require.NoError(t, PublishStatusChange(context.Background(), publisher, StatusChange{
			AccountID: "account", ContentID: "content", TranslationID: "translation", LocaleID: "locale",
			From: test.from, To: test.to,
		}))
		if test.want == "" {
			require.Empty(t, publisher.published, "%s to %s", test.from, test.to)
			continue
		}
		require.Equal(t, []events.Event{{
			Name: test.want, AccountID: "account", SubjectID: "content",
			Data: map[string]string{"translation_id": "translation", "locale_id": "locale"},
		}}, publisher.published, "%s to %s", test.from, test.to)
	}
}
