package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/httpserver"
	"github.com/korwlik23/go-api-starter/internal/platform/redis"
)

// buildRedisClient returns nil when Redis is off. An unreachable Redis is
// logged instead of failing startup: readiness decides whether it matters, and
// the client reconnects on its own.
func buildRedisClient(
	ctx context.Context,
	cfg config.RedisConfig,
	app string,
	logger *slog.Logger,
) (*redis.Client, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	client, err := redis.NewClient(cfg, app)
	if err != nil {
		return nil, err
	}
	if err := client.Ping(ctx); err != nil {
		logger.WarnContext(ctx, "redis check failed at startup", slog.String("error", err.Error()))
	}
	return client, nil
}

// redisProbe takes the API out of rotation only when a selected driver cannot
// work without Redis.
func redisProbe(client *redis.Client, required bool) httpserver.Probe {
	return httpserver.Probe{Name: "redis", Critical: required, Check: client.Ping}
}

// closeAll releases dependencies in the given order, even when one fails.
func closeAll(closers ...func() error) func() error {
	return func() error {
		var err error
		for _, closer := range closers {
			err = errors.Join(err, closer())
		}
		return err
	}
}
