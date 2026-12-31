package application

import (
	"context"

	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
)

// FollowEvents updates the index as soon as public content changes. CatchUp
// covers everything that has no event, such as saved drafts.
type FollowEvents struct{ sync *SyncContent }

func NewFollowEvents(sync *SyncContent) (*FollowEvents, error) {
	if sync == nil {
		return nil, ErrInvalidDependencies
	}
	return &FollowEvents{sync: sync}, nil
}

func (*FollowEvents) ID() string { return "search.follow" }

func (*FollowEvents) Handles(name string) bool {
	return name == events.ContentPublished || name == events.ContentUnpublished || name == events.ContentDeleted
}

func (follow *FollowEvents) Handle(ctx context.Context, event events.Event) error {
	return follow.sync.Execute(ctx, ports.ContentRef{AccountID: event.AccountID, ContentID: event.SubjectID})
}

var _ events.Subscriber = (*FollowEvents)(nil)
