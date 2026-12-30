package ports

import (
	"context"
	"errors"

	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/domain"
)

var (
	ErrNotFound = errors.New("feature_flags: flag not found")
	ErrKeyTaken = errors.New("feature_flags: flag key already in use")
)

type Repository interface {
	// List returns every flag ordered by key.
	List(ctx context.Context) ([]domain.Flag, error)
	Find(ctx context.Context, key string) (domain.Flag, error)
	Create(ctx context.Context, flag domain.Flag) error
	// Update writes the flag only while the stored version is still
	// expectedVersion, and reports domain.ErrVersionConflict otherwise.
	Update(ctx context.Context, flag domain.Flag, expectedVersion int64) error
	Delete(ctx context.Context, key string) error
}
