package gorm

import (
	"testing"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/stretchr/testify/require"
)

func TestTheItemHasTheMostVisibleStatusOfItsLanguages(t *testing.T) {
	t.Parallel()

	for want, statuses := range map[publishingdomain.Status][]publishingdomain.Status{
		publishingdomain.StatusPublished: {publishingdomain.StatusDraft, publishingdomain.StatusPublished},
		publishingdomain.StatusScheduled: {publishingdomain.StatusReview, publishingdomain.StatusScheduled},
		publishingdomain.StatusReview:    {publishingdomain.StatusArchived, publishingdomain.StatusReview},
		publishingdomain.StatusDraft:     {publishingdomain.StatusArchived, publishingdomain.StatusDraft},
		publishingdomain.StatusArchived:  {publishingdomain.StatusArchived},
	} {
		require.Equal(t, want, itemStatus(statuses))
	}
}
