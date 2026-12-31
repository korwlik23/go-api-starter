package app

import (
	"crypto/rand"
	"errors"
	"log/slog"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/config"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/ratelimit"
	"github.com/korwlik23/go-api-starter/internal/platform/redis"
)

const (
	maximumRateLimitClients = 10_000
	rateLimitRetryInterval  = 5 * time.Second
	webhookTestPolicy       = "webhook_test"
	webhookTestCapacity     = 10
	publicSearchPolicy      = "public_search"
	publicSearchCapacity    = 60
	pageViewPolicy          = "page_view"
	pageViewCapacity        = 60
	accessTokenPolicy       = "access_token"
	accessTokenCapacity     = 60
)

type rateLimiting struct {
	limiter   ratelimit.Decider
	clientKey platformmiddleware.ClientKeyer
}

// buildRateLimiting counts requests in memory for one instance or in Redis for
// all of them. When Redis fails, each instance limits on its own again.
func buildRateLimiting(
	cfg config.Config,
	client *redis.Client,
	logger *slog.Logger,
) (rateLimiting, error) {
	policies := map[string]ratelimit.Policy{
		"baseline":         ratelimit.Policy(cfg.RateLimits.Baseline),
		"login":            ratelimit.Policy(cfg.RateLimits.Login),
		"recovery":         ratelimit.Policy(cfg.RateLimits.Recovery),
		"mfa":              ratelimit.Policy(cfg.RateLimits.MFA),
		webhookTestPolicy:  {Capacity: webhookTestCapacity, Window: time.Minute},
		publicSearchPolicy: {Capacity: publicSearchCapacity, Window: time.Minute},
		pageViewPolicy:     {Capacity: pageViewCapacity, Window: time.Minute},
		accessTokenPolicy:  {Capacity: accessTokenCapacity, Window: time.Minute},
	}
	local, err := ratelimit.NewLimiter(policies, ratelimit.Options{
		Clock: time.Now, MaxEntriesPerPolicy: maximumRateLimitClients,
	})
	if err != nil {
		return rateLimiting{}, err
	}
	switch cfg.RateLimits.Store {
	case "", "memory":
		var secret [32]byte
		if _, err := rand.Read(secret[:]); err != nil {
			return rateLimiting{}, errors.New("app: client key entropy unavailable")
		}
		return newRateLimiting(local, secret)
	case "redis":
		shared, err := ratelimit.NewRedis(client, policies)
		if err != nil {
			return rateLimiting{}, err
		}
		limiter, err := ratelimit.NewFallback(shared, local, ratelimit.FallbackOptions{
			Clock: time.Now, RetryInterval: rateLimitRetryInterval,
			OnChange: func(err error) {
				if err != nil {
					logger.Warn("redis rate limit unavailable, limiting per instance",
						slog.String("error", err.Error()))
					return
				}
				logger.Info("redis rate limit restored")
			},
		})
		if err != nil {
			return rateLimiting{}, err
		}
		// Every instance must derive the same key for the same client.
		secret, err := platformcrypto.NewFingerprinter(
			[]byte(cfg.Authentication.AttemptFingerprintKey), "http.rate-limit.client.v1",
		)
		if err != nil {
			return rateLimiting{}, err
		}
		return newRateLimiting(limiter, secret.Sum("client-key"))
	default:
		return rateLimiting{}, errors.New("ratelimit: unsupported store")
	}
}

func newRateLimiting(limiter ratelimit.Decider, secret [32]byte) (rateLimiting, error) {
	clientKey, err := platformmiddleware.NewHMACClientKeyer(secret[:])
	if err != nil {
		return rateLimiting{}, err
	}
	return rateLimiting{limiter: limiter, clientKey: clientKey}, nil
}
