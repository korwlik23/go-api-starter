package ports

import (
	"context"
	"errors"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/domain"
)

var (
	ErrNotFound    = errors.New("api_keys: key not found")
	ErrPrefixTaken = errors.New("api_keys: prefix already in use")
)

// Repository stores API keys. Owner-scoped reads and writes take both the
// account and the owner so one user can never see or revoke another's key.
type Repository interface {
	Create(ctx context.Context, key domain.APIKey) error
	ListForOwner(ctx context.Context, accountID string, ownerUserID string) ([]domain.APIKey, error)
	FindForOwner(ctx context.Context, accountID string, ownerUserID string, id string) (domain.APIKey, error)
	// Revoke sets revoked_at once and returns the stored key; revoking an
	// already revoked key returns it unchanged.
	Revoke(ctx context.Context, accountID string, ownerUserID string, id string, at time.Time) (domain.APIKey, error)
	FindByPrefix(ctx context.Context, prefix string) (domain.APIKey, error)
	// TouchLastUsed records use at most once per minute per key.
	TouchLastUsed(ctx context.Context, id string, at time.Time) error
}
