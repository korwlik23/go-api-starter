package content

import (
	"context"
	"testing"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
	"github.com/stretchr/testify/require"
)

const publicImageID = "018f1f64-7b2a-7c10-8bf2-3c40d5f67590"

type publishedTranslationFake struct {
	detail ports.ContentDetail
	err    error
}

func (fake publishedTranslationFake) FindPublishedTranslation(context.Context, string, string) (ports.ContentDetail, error) {
	return fake.detail, fake.err
}

func TestPublicImagesShowsOnlyImagesOfPublishedContent(t *testing.T) {
	t.Parallel()

	content := func(status publishingdomain.Status, blocks ...publishingdomain.Block) publishedTranslationFake {
		detail := publicContentDetail(publicEnglishLocaleID, status)
		detail.Blocks = blocks
		return publishedTranslationFake{detail: detail}
	}
	image := publishingdomain.Block{Type: publishingdomain.BlockImage, Data: map[string]any{"asset_id": "018F1F64-7B2A-7C10-8BF2-3C40D5F67590", "alt": "House"}}
	mention := publishingdomain.Block{Type: publishingdomain.BlockText, Data: map[string]any{"text": publicImageID, "asset_id": publicImageID}}

	for name, test := range map[string]struct {
		source publishedTranslationFake
		want   bool
	}{
		"published image":     {content(publishingdomain.StatusPublished, mention, image), true},
		"not an image block":  {content(publishingdomain.StatusPublished, mention), false},
		"draft":               {content(publishingdomain.StatusDraft, image), false},
		"unknown translation": {publishedTranslationFake{err: ports.ErrContentNotFound}, false},
	} {
		images, err := NewPublicImages(test.source)
		require.NoError(t, err)
		shown, err := images.Shows(t.Context(), publicAccountID, publicTranslationID, publicImageID)
		require.NoError(t, err, name)
		require.Equal(t, test.want, shown, name)
	}
	_, err := NewPublicImages(nil)
	require.Error(t, err)
}
