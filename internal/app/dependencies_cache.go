package app

import (
	"errors"
	"log/slog"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/cache"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/redis"
)

const (
	defaultCacheEntries     = 2048
	defaultCacheBytes       = 16 << 20
	defaultCacheEntryBytes  = 1 << 20
	defaultCacheTTL         = time.Minute
	defaultCacheStaleWindow = 30 * time.Second
)

// buildCacheStore returns the cache for public read models. Memory is private
// to one instance; Redis lets every instance see the same invalidations.
func buildCacheStore(
	cfg config.CacheConfig,
	client *redis.Client,
	logger *slog.Logger,
	metrics cache.MetricsHook,
) (cache.Cache, error) {
	switch cfg.Store {
	case "", "memory":
		memory, err := cache.NewMemory(cache.MemoryOptions{
			MaxEntries: defaultCacheEntries, MaxBytes: defaultCacheBytes,
			DefaultTTL: defaultCacheTTL, DefaultStaleIfError: defaultCacheStaleWindow,
			Now: time.Now, Metrics: metrics,
		})
		if err != nil {
			return nil, err
		}
		return memory, nil
	case "redis":
		shared, err := cache.NewRedis(client, cache.RedisOptions{
			MaxEntryBytes: defaultCacheEntryBytes,
			DefaultTTL:    defaultCacheTTL, DefaultStaleIfError: defaultCacheStaleWindow,
			Now: time.Now, Metrics: metrics,
			OnFailure: func(operation string, err error) {
				logger.Warn("redis cache failed",
					slog.String("operation", operation), slog.String("error", err.Error()))
			},
		})
		if err != nil {
			return nil, err
		}
		return shared, nil
	default:
		return nil, errors.New("cache: unsupported store")
	}
}
