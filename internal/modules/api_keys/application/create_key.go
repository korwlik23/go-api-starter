package application

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
)

const (
	prefixAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	prefixLength   = 8
	prefixAttempts = 5
)

type CreateKeyDependencies struct {
	Repository   ports.Repository
	Transactions database.Transactor
	Permissions  GrantedPermissions
	Auditor      Auditor
	Secrets      SecretCodec
	NewID        func() (string, error)
	Now          Clock
	// NewPrefix defaults to a random 8-character [a-z0-9] prefix.
	NewPrefix func() (string, error)
}

type CreateKeyCommand struct {
	AccountID   string
	ActorUserID string
	RequestID   string
	Name        string
	Scopes      []string
	ExpiresAt   *time.Time
}

// CreatedKey carries the full token. It is returned once and never stored.
type CreatedKey struct {
	Key   domain.APIKey
	Token string
}

type CreateKey struct{ dependencies CreateKeyDependencies }

func NewCreateKey(dependencies CreateKeyDependencies) (*CreateKey, error) {
	if dependencies.Repository == nil || dependencies.Transactions == nil ||
		dependencies.Permissions == nil || dependencies.Auditor == nil ||
		dependencies.Secrets == nil || dependencies.NewID == nil || dependencies.Now == nil {
		return nil, ErrInvalidDependencies
	}
	if dependencies.NewPrefix == nil {
		dependencies.NewPrefix = randomPrefix
	}
	return &CreateKey{dependencies: dependencies}, nil
}

func (useCase *CreateKey) Execute(ctx context.Context, command CreateKeyCommand) (CreatedKey, error) {
	if strings.TrimSpace(command.AccountID) == "" || strings.TrimSpace(command.ActorUserID) == "" {
		return CreatedKey{}, ErrInvalidRequest
	}
	scopes, err := domain.NormalizeScopes(command.Scopes)
	if err != nil {
		return CreatedKey{}, err
	}
	granted, err := useCase.dependencies.Permissions.GrantedPermissions(ctx, command.ActorUserID, command.AccountID)
	if err != nil {
		return CreatedKey{}, err
	}
	for _, scope := range scopes {
		if !slices.Contains(granted, scope) {
			return CreatedKey{}, ErrScopeNotGranted
		}
	}

	for range prefixAttempts {
		created, err := useCase.attempt(ctx, command, scopes)
		if errors.Is(err, ports.ErrPrefixTaken) {
			continue
		}
		return created, err
	}
	return CreatedKey{}, ports.ErrPrefixTaken
}

func (useCase *CreateKey) attempt(ctx context.Context, command CreateKeyCommand, scopes []string) (CreatedKey, error) {
	id, err := useCase.dependencies.NewID()
	if err != nil {
		return CreatedKey{}, err
	}
	prefix, err := useCase.dependencies.NewPrefix()
	if err != nil {
		return CreatedKey{}, err
	}
	secret, err := useCase.dependencies.Secrets.Generate()
	if err != nil {
		return CreatedKey{}, err
	}
	key, err := domain.NewKey(domain.NewKeyInput{
		ID: id, AccountID: command.AccountID, OwnerUserID: command.ActorUserID,
		Name: command.Name, Prefix: prefix, SecretHash: secret.Hash,
		Scopes: scopes, ExpiresAt: command.ExpiresAt, Now: useCase.dependencies.Now().UTC(),
	})
	if err != nil {
		return CreatedKey{}, err
	}
	err = useCase.dependencies.Transactions.WithinTransaction(ctx, func(transactionContext context.Context) error {
		if err := useCase.dependencies.Repository.Create(transactionContext, key); err != nil {
			return err
		}
		return useCase.dependencies.Auditor.RecordKeyEvent(transactionContext, KeyAuditEvent{
			Action: AuditKeyCreated, AccountID: key.AccountID, ActorUserID: command.ActorUserID,
			RequestID: command.RequestID, KeyID: key.ID, Prefix: key.Prefix, Scopes: key.Scopes,
		})
	})
	if err != nil {
		return CreatedKey{}, err
	}
	return CreatedKey{Key: key, Token: domain.FormatToken(key.Prefix, secret.Raw)}, nil
}

func randomPrefix() (string, error) {
	// 252 is the largest multiple of 36 below 256; rejecting bytes above it
	// keeps every character equally likely.
	result := make([]byte, 0, prefixLength)
	buffer := make([]byte, 16)
	for len(result) < prefixLength {
		if _, err := rand.Read(buffer); err != nil {
			return "", err
		}
		for _, value := range buffer {
			if value < 252 && len(result) < prefixLength {
				result = append(result, prefixAlphabet[int(value)%len(prefixAlphabet)])
			}
		}
	}
	return string(result), nil
}
