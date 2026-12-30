package application

import (
	"context"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
)

// StatusChange is a write to one translation of a content item.
type StatusChange struct {
	AccountID     string
	ContentID     string
	TranslationID string
	LocaleID      string
	From          publishingdomain.Status
	To            publishingdomain.Status
}

// PublishStatusChange announces a write that changes what the public can see.
// Published content that is written again and stays published is announced too.
func PublishStatusChange(ctx context.Context, publisher events.Publisher, change StatusChange) error {
	name := ""
	switch {
	case change.To == publishingdomain.StatusPublished:
		name = events.ContentPublished
	case change.From == publishingdomain.StatusPublished:
		name = events.ContentUnpublished
	}
	if publisher == nil || name == "" {
		return nil
	}
	return publisher.Publish(ctx, contentEvent(name, change))
}

// PublishDeletion announces deleted content.
func PublishDeletion(ctx context.Context, publisher events.Publisher, change StatusChange) error {
	if publisher == nil {
		return nil
	}
	return publisher.Publish(ctx, contentEvent(events.ContentDeleted, change))
}

func contentEvent(name string, change StatusChange) events.Event {
	return events.Event{
		Name: name, AccountID: change.AccountID, SubjectID: change.ContentID,
		Data: map[string]string{"translation_id": change.TranslationID, "locale_id": change.LocaleID},
	}
}
