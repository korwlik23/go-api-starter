package application

import (
	"context"
	"errors"
	"io"
	"strings"

	mediadomain "github.com/korwlik23/go-api-starter/internal/modules/media/domain"
	mediaports "github.com/korwlik23/go-api-starter/internal/modules/media/ports"
	platformstorage "github.com/korwlik23/go-api-starter/internal/platform/storage"
)

type assetReader interface {
	GetAsset(ctx context.Context, accountID, assetID string) (mediadomain.Asset, error)
}

type objectOpener interface {
	Open(ctx context.Context, key string) (io.ReadCloser, platformstorage.ObjectInfo, error)
}

type publishedImages interface {
	Shows(ctx context.Context, accountID, translationID, assetID string) (bool, error)
}

// PublicImages opens uploaded images for visitors. Files stay private until
// published content of the public account shows them.
type PublicImages struct {
	assets    assetReader
	storage   objectOpener
	published publishedImages
	accountID string
}

func NewPublicImages(assets assetReader, storage objectOpener, published publishedImages, accountID string) (*PublicImages, error) {
	if assets == nil || storage == nil || published == nil || strings.TrimSpace(accountID) == "" {
		return nil, ErrInvalidService
	}
	return &PublicImages{assets: assets, storage: storage, published: published, accountID: strings.TrimSpace(accountID)}, nil
}

// Open returns ErrAssetNotFound for everything a visitor may not see. The
// caller closes the reader.
func (images *PublicImages) Open(ctx context.Context, translationID, assetID string) (mediadomain.Asset, io.ReadCloser, error) {
	shown, err := images.published.Shows(ctx, images.accountID, translationID, assetID)
	if err != nil {
		return mediadomain.Asset{}, nil, err
	}
	if !shown {
		return mediadomain.Asset{}, nil, mediaports.ErrAssetNotFound
	}
	asset, err := images.assets.GetAsset(ctx, images.accountID, assetID)
	if err != nil {
		return mediadomain.Asset{}, nil, err
	}
	if !strings.HasPrefix(asset.MIMEType, "image/") {
		return mediadomain.Asset{}, nil, mediaports.ErrAssetNotFound
	}
	body, _, err := images.storage.Open(ctx, asset.StorageKey)
	if errors.Is(err, platformstorage.ErrObjectNotFound) {
		return mediadomain.Asset{}, nil, mediaports.ErrAssetNotFound
	}
	if err != nil {
		return mediadomain.Asset{}, nil, err
	}
	return asset, body, nil
}
