package app

import (
	"context"
	"fmt"
	"strings"

	medialocal "github.com/korwlik23/go-api-starter/internal/modules/media/adapters/storage/local"
	medias3 "github.com/korwlik23/go-api-starter/internal/modules/media/adapters/storage/s3"
	mediaports "github.com/korwlik23/go-api-starter/internal/modules/media/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	platformstorage "github.com/korwlik23/go-api-starter/internal/platform/storage"
)

func buildMediaStorage(
	configuration config.MediaConfig,
) (mediaports.Storage, func(context.Context) error, error) {
	driver := strings.TrimSpace(configuration.StorageDriver)
	if driver == "" {
		driver = "local"
	}
	switch driver {
	case "local":
		provider, err := medialocal.NewProvider(configuration.StorageRoot)
		if err != nil {
			return nil, nil, fmt.Errorf("media: configure local storage")
		}
		return provider, func(ctx context.Context) error {
			return checkStorageRoot(ctx, configuration.StorageRoot)
		}, nil
	case "s3":
		provider, err := medias3.NewProvider(platformstorage.S3Config{
			Endpoint: configuration.S3.Endpoint, Region: configuration.S3.Region,
			Bucket: configuration.S3.Bucket, AccessKey: configuration.S3.AccessKey,
			SecretKey: configuration.S3.SecretKey, UsePathStyle: configuration.S3.UsePathStyle,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("media: configure S3 storage")
		}
		return provider, provider.Check, nil
	default:
		return nil, nil, fmt.Errorf("media: unsupported storage driver")
	}
}

func mediaStorageConfigured(configuration config.MediaConfig) bool {
	driver := strings.TrimSpace(configuration.StorageDriver)
	if driver == "" {
		driver = "local"
	}
	return driver == "s3" || driver == "local" && strings.TrimSpace(configuration.StorageRoot) != ""
}
