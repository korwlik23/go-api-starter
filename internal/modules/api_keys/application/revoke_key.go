package application

import (
	"context"
	"strings"

	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
)

type RevokeKeyDependencies struct {
	Repository   ports.Repository
	Transactions database.Transactor
	Auditor      Auditor
	Now          Clock
}

type RevokeKeyCommand struct {
	AccountID   string
	ActorUserID string
	RequestID   string
	KeyID       string
}

// RevokeKey revokes one of the caller's own keys. Revoking twice is a no-op
// that is not audited again; another user's key reads as not found.
type RevokeKey struct{ dependencies RevokeKeyDependencies }

func NewRevokeKey(dependencies RevokeKeyDependencies) (*RevokeKey, error) {
	if dependencies.Repository == nil || dependencies.Transactions == nil ||
		dependencies.Auditor == nil || dependencies.Now == nil {
		return nil, ErrInvalidDependencies
	}
	return &RevokeKey{dependencies: dependencies}, nil
}

func (useCase *RevokeKey) Execute(ctx context.Context, command RevokeKeyCommand) (domain.APIKey, error) {
	if strings.TrimSpace(command.AccountID) == "" || strings.TrimSpace(command.ActorUserID) == "" ||
		strings.TrimSpace(command.KeyID) == "" {
		return domain.APIKey{}, ErrInvalidRequest
	}
	var revoked domain.APIKey
	err := useCase.dependencies.Transactions.WithinTransaction(ctx, func(transactionContext context.Context) error {
		existing, err := useCase.dependencies.Repository.FindForOwner(transactionContext, command.AccountID, command.ActorUserID, command.KeyID)
		if err != nil {
			return err
		}
		revoked, err = useCase.dependencies.Repository.Revoke(transactionContext, command.AccountID, command.ActorUserID, command.KeyID, useCase.dependencies.Now().UTC())
		if err != nil || existing.RevokedAt != nil {
			return err
		}
		return useCase.dependencies.Auditor.RecordKeyEvent(transactionContext, KeyAuditEvent{
			Action: AuditKeyRevoked, AccountID: command.AccountID, ActorUserID: command.ActorUserID,
			RequestID: command.RequestID, KeyID: revoked.ID, Prefix: revoked.Prefix,
		})
	})
	return revoked, err
}
