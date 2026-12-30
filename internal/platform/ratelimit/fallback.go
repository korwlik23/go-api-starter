package ratelimit

import (
	"errors"
	"sync"
	"time"
)

// Decider is the behavior shared by every limiter.
type Decider interface {
	Allow(policyName, clientKey string) (Decision, error)
}

type FallbackOptions struct {
	Clock func() time.Time
	// RetryInterval is how long a failed primary is left alone.
	RetryInterval time.Duration
	// OnChange receives the error when an outage starts and nil when it ends.
	OnChange func(error)
}

// Fallback keeps limiting per instance while the shared limiter is down.
// Refusing every request would turn a Redis outage into an API outage, and
// allowing every request would leave login open to guessing.
type Fallback struct {
	primary Decider
	local   Decider
	options FallbackOptions

	mu      sync.Mutex
	down    bool
	retryAt time.Time
}

func NewFallback(primary, local Decider, options FallbackOptions) (*Fallback, error) {
	if primary == nil || local == nil || options.Clock == nil ||
		options.RetryInterval <= 0 || options.OnChange == nil {
		return nil, errors.New("ratelimit: invalid fallback configuration")
	}
	return &Fallback{primary: primary, local: local, options: options}, nil
}

func (limiter *Fallback) Allow(policyName, clientKey string) (Decision, error) {
	usePrimary, probing := limiter.begin()
	if !usePrimary {
		return limiter.local.Allow(policyName, clientKey)
	}
	decision, err := limiter.primary.Allow(policyName, clientKey)
	limiter.finish(probing, err)
	if err != nil {
		return limiter.local.Allow(policyName, clientKey)
	}
	return decision, nil
}

// begin lets a single request test a failed primary per interval, so the
// others never wait for its timeout.
func (limiter *Fallback) begin() (usePrimary, probing bool) {
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	if !limiter.down {
		return true, false
	}
	now := limiter.options.Clock()
	if now.Before(limiter.retryAt) {
		return false, false
	}
	limiter.retryAt = now.Add(limiter.options.RetryInterval)
	return true, true
}

func (limiter *Fallback) finish(probing bool, err error) {
	limiter.mu.Lock()
	changed := false
	switch {
	case err != nil:
		changed = !limiter.down
		limiter.down = true
		limiter.retryAt = limiter.options.Clock().Add(limiter.options.RetryInterval)
	case probing:
		changed = limiter.down
		limiter.down = false
	}
	limiter.mu.Unlock()
	if changed {
		limiter.options.OnChange(err)
	}
}
