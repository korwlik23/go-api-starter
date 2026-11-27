package ports

import (
	"context"
	"errors"

	"github.com/korwlik23/go-api-starter/internal/modules/settings/domain"
)

var ErrNotFound = errors.New("settings: setting not found")

type Repository interface {
	List(context.Context) ([]domain.Setting, error)
	Find(context.Context, string) (domain.Setting, error)
	Save(context.Context, domain.Setting, int64) error
}
