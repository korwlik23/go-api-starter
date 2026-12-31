package content

import (
	"context"
	"errors"
	"strings"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
)

type publishedTranslationReader interface {
	FindPublishedTranslation(ctx context.Context, accountID, translationID string) (ports.ContentDetail, error)
}

// PublicImages tells which uploaded images visitors may see: only those that
// content shows at this moment while it is published.
type PublicImages struct {
	content publishedTranslationReader
}

func NewPublicImages(content publishedTranslationReader) (*PublicImages, error) {
	if content == nil {
		return nil, ErrInvalidPublicResolver
	}
	return &PublicImages{content: content}, nil
}

// Shows reports whether an image block of the published translation uses the asset.
func (images *PublicImages) Shows(ctx context.Context, accountID, translationID, assetID string) (bool, error) {
	detail, err := images.content.FindPublishedTranslation(ctx, accountID, translationID)
	if errors.Is(err, ports.ErrContentNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !isPublishedDetail(detail, accountID) {
		return false, nil
	}
	for _, block := range detail.Blocks {
		if block.Type == publishingdomain.BlockImage &&
			strings.EqualFold(strings.TrimSpace(stringValue(block.Data["asset_id"])), assetID) {
			return true, nil
		}
	}
	return false, nil
}
