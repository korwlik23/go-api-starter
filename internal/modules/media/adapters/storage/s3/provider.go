// Package s3 adapts the platform S3 object store to the media storage port.
package s3

import (
	"context"
	"io"

	mediaports "github.com/korwlik23/go-api-starter/internal/modules/media/ports"
	platformstorage "github.com/korwlik23/go-api-starter/internal/platform/storage"
)

type Provider struct {
	store *platformstorage.S3Provider
}

func NewProvider(configuration platformstorage.S3Config) (*Provider, error) {
	store, err := platformstorage.NewS3Provider(configuration)
	if err != nil {
		return nil, err
	}
	return &Provider{store: store}, nil
}

func (provider *Provider) Put(
	ctx context.Context,
	request platformstorage.PutRequest,
) (platformstorage.ObjectInfo, error) {
	if provider == nil || provider.store == nil {
		return platformstorage.ObjectInfo{}, platformstorage.ErrInvalidProvider
	}
	return provider.store.Put(ctx, request)
}

func (provider *Provider) Stat(
	ctx context.Context,
	key string,
) (platformstorage.ObjectInfo, error) {
	if provider == nil || provider.store == nil {
		return platformstorage.ObjectInfo{}, platformstorage.ErrInvalidProvider
	}
	return provider.store.Stat(ctx, key)
}

func (provider *Provider) Delete(ctx context.Context, key string) error {
	if provider == nil || provider.store == nil {
		return platformstorage.ErrInvalidProvider
	}
	return provider.store.Delete(ctx, key)
}

func (provider *Provider) Open(
	ctx context.Context,
	key string,
) (io.ReadCloser, platformstorage.ObjectInfo, error) {
	if provider == nil || provider.store == nil {
		return nil, platformstorage.ObjectInfo{}, platformstorage.ErrInvalidProvider
	}
	return provider.store.Open(ctx, key)
}

func (provider *Provider) Check(ctx context.Context) error {
	if provider == nil || provider.store == nil {
		return platformstorage.ErrInvalidProvider
	}
	return provider.store.Check(ctx)
}

var _ mediaports.Storage = (*Provider)(nil)
