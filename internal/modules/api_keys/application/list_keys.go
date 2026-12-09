package application

import (
	"context"
	"strings"

	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/ports"
)

// ListKeys returns the caller's own keys in their account. Secrets and hashes
// never leave the module; the transport maps only display fields.
type ListKeys struct{ repository ports.Repository }

func NewListKeys(repository ports.Repository) (*ListKeys, error) {
	if repository == nil {
		return nil, ErrInvalidDependencies
	}
	return &ListKeys{repository: repository}, nil
}

func (useCase *ListKeys) Execute(ctx context.Context, accountID, ownerUserID string) ([]domain.APIKey, error) {
	if strings.TrimSpace(accountID) == "" || strings.TrimSpace(ownerUserID) == "" {
		return nil, ErrInvalidRequest
	}
	return useCase.repository.ListForOwner(ctx, accountID, ownerUserID)
}
