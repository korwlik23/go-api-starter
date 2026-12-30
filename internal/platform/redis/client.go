// Package redis owns the shared Redis connection used by the optional Redis
// adapters.
package redis

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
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
	ErrRejected             = errors.New("redis: command rejected")
)

// The library writes plain text to stderr on every failed dial. Callers report
// failures through the structured logger instead.
var silenceLibraryLogs = sync.OnceFunc(logging.Disable)

type Client struct {
	commands *goredis.Client
	prefix   string
}

// NewClient prepares a connection pool without dialing, so the API can start
// before Redis does and reconnects on its own after an outage. The app name
// scopes every key, because several projects may share one Redis.
func NewClient(cfg config.RedisConfig, app string) (*Client, error) {
	app = strings.TrimSpace(app)
	if !cfg.Enabled || cfg.Address == "" || cfg.Database < 0 || app == "" {
		return nil, ErrInvalidConfiguration
	}
	silenceLibraryLogs()
	return &Client{prefix: url.QueryEscape(app) + ":", commands: goredis.NewClient(&goredis.Options{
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

func (client *Client) Ping(ctx context.Context) error {
	if client == nil {
		return ErrUnavailable
	}
	return Error(client.commands.Ping(ctx).Err())
}

// Commands gives adapters access to Redis. Build every key with Key.
func (client *Client) Commands() goredis.Cmdable {
	return client.commands
}

// Key scopes a key to this app.
func (client *Client) Key(name string) string {
	return client.prefix + name
}

// Error maps a driver error to a stable one. Driver detail can contain the
// server address or command arguments, so only the reply code is kept.
func Error(err error) error {
	var reply goredis.Error
	switch {
	case err == nil:
		return nil
	case goredis.IsAuthError(err):
		return ErrAuthentication
	case errors.As(err, &reply):
		code, _, _ := strings.Cut(reply.Error(), " ")
		return fmt.Errorf("%w: %s", ErrRejected, code)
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
