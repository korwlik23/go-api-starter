// Package redis owns the shared Redis connection used by the optional Redis
// adapters.
package redis

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/config"
	goredis "github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/logging"
)

// Redis sits on the request path, so an outage has to surface quickly instead
// of holding requests for the library defaults of several seconds.
const (
	dialTimeout    = 2 * time.Second
	commandTimeout = time.Second
	maxRetries     = 1
)

var (
	ErrInvalidConfiguration = errors.New("redis: invalid configuration")
	ErrUnavailable          = errors.New("redis: unavailable")
	ErrAuthentication       = errors.New("redis: authentication rejected")
)

// The library writes plain text to stderr on every failed dial. Callers report
// failures through the structured logger instead.
var silenceLibraryLogs = sync.OnceFunc(logging.Disable)

type Client struct {
	commands *goredis.Client
}

// NewClient prepares a connection pool without dialing, so the API can start
// before Redis does and reconnects on its own after an outage.
func NewClient(cfg config.RedisConfig) (*Client, error) {
	if !cfg.Enabled || cfg.Address == "" || cfg.Database < 0 {
		return nil, ErrInvalidConfiguration
	}
	silenceLibraryLogs()
	return &Client{commands: goredis.NewClient(&goredis.Options{
		Addr:                  cfg.Address,
		Password:              cfg.Password,
		DB:                    cfg.Database,
		DialTimeout:           dialTimeout,
		DialerRetries:         1,
		ReadTimeout:           commandTimeout,
		WriteTimeout:          commandTimeout,
		MaxRetries:            maxRetries,
		ContextTimeoutEnabled: true,
	})}, nil
}

// Ping reports a stable error; the driver detail contains the server address.
func (client *Client) Ping(ctx context.Context) error {
	if client == nil {
		return ErrUnavailable
	}
	err := client.commands.Ping(ctx).Err()
	switch {
	case err == nil:
		return nil
	case goredis.IsAuthError(err):
		return ErrAuthentication
	default:
		return ErrUnavailable
	}
}

func (client *Client) Close() error {
	if client == nil {
		return nil
	}
	return client.commands.Close()
}
