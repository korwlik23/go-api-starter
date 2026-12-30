package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/redis"
	goredis "github.com/redis/go-redis/v9"
)

// The limiter runs before every request, so it gives up sooner than other
// Redis users.
const redisTimeout = 500 * time.Millisecond

var errRedisClientRequired = errors.New("ratelimit: redis client is required")

// takeToken is the same token bucket as Limiter, in whole numbers: spending a
// token adds one window (µs) of debt and every elapsed µs repays "capacity".
// It uses the Redis clock, so instances with different clocks still agree.
// It returns 0 when allowed, otherwise the wait in µs.
var takeToken = goredis.NewScript(`
local capacity = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local time = redis.call('TIME')
local now = tonumber(time[1]) * 1000000 + tonumber(time[2])
local saved = redis.call('HMGET', KEYS[1], 'debt', 'at')
local debt = tonumber(saved[1]) or 0
local at = tonumber(saved[2]) or now
if now > at then
  debt = math.max(0, debt - math.min(now - at, window) * capacity)
  at = now
end
local excess = debt + window - window * capacity
if excess > 0 then
  return math.ceil(excess / capacity)
end
redis.call('HSET', KEYS[1], 'debt', string.format('%.0f', debt + window), 'at', string.format('%.0f', at))
redis.call('PEXPIRE', KEYS[1], string.format('%.0f', math.ceil(window / 1000)))
return 0
`)

// Redis counts requests in one place for every API instance.
type Redis struct {
	client   *redis.Client
	policies map[string]Policy
}

func NewRedis(client *redis.Client, policies map[string]Policy) (*Redis, error) {
	if client == nil {
		return nil, errRedisClientRequired
	}
	copied := make(map[string]Policy, len(policies))
	for name, policy := range policies {
		if strings.TrimSpace(name) == "" {
			return nil, errors.New("ratelimit: policy name is required")
		}
		if policy.Capacity <= 0 || policy.Window < time.Microsecond {
			return nil, fmt.Errorf("ratelimit: policy %q must have positive capacity and window", name)
		}
		copied[name] = policy
	}
	return &Redis{client: client, policies: copied}, nil
}

func (limiter *Redis) Allow(policyName, clientKey string) (Decision, error) {
	policy, exists := limiter.policies[policyName]
	if !exists {
		return Decision{}, fmt.Errorf("ratelimit: unknown policy %q", policyName)
	}
	if clientKey == "" {
		return Decision{}, errClientKeyRequired
	}
	ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
	defer cancel()
	key := limiter.client.Key("ratelimit:" + policyName + ":" + clientKey)
	wait, err := takeToken.Run(ctx, limiter.client.Commands(), []string{key},
		policy.Capacity, policy.Window.Microseconds()).Int64()
	if err != nil {
		return Decision{}, redis.Error(err)
	}
	if wait > 0 {
		return Decision{
			Reason: DenialRateExceeded, RetryAfter: time.Duration(wait) * time.Microsecond,
		}, nil
	}
	return Decision{Allowed: true}, nil
}
