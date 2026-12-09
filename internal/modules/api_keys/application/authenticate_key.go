package application

import (
	"context"
	"errors"

	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/ports"
)

type AuthenticateKeyDependencies struct {
	Repository ports.Repository
	Secrets    SecretCodec
	Owners     Owners
	Now        Clock
	// OnTouchFailure is told when last-used could not be recorded; the
	// request still succeeds.
	OnTouchFailure func(error)
}

// Principal is who a valid key acts as, and the most it may do.
type Principal struct {
	KeyID       string
	AccountID   string
	OwnerUserID string
	Scopes      []string
}

type AuthenticateKey struct{ dependencies AuthenticateKeyDependencies }

func NewAuthenticateKey(dependencies AuthenticateKeyDependencies) (*AuthenticateKey, error) {
	if dependencies.Repository == nil || dependencies.Secrets == nil ||
		dependencies.Owners == nil || dependencies.Now == nil {
		return nil, ErrInvalidDependencies
	}
	return &AuthenticateKey{dependencies: dependencies}, nil
}

// Execute checks a presented token. Every refusal is ErrUnauthenticated;
// only storage failures come back as other errors.
func (useCase *AuthenticateKey) Execute(ctx context.Context, rawToken string) (Principal, error) {
	prefix, secret, err := domain.ParseToken(rawToken)
	if err != nil {
		return Principal{}, ErrUnauthenticated
	}
	key, err := useCase.dependencies.Repository.FindByPrefix(ctx, prefix)
	if errors.Is(err, ports.ErrNotFound) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, err
	}
	if !useCase.dependencies.Secrets.Matches(secret, key.SecretHash) {
		return Principal{}, ErrUnauthenticated
	}
	now := useCase.dependencies.Now().UTC()
	if key.UsableAt(now) != nil {
		return Principal{}, ErrUnauthenticated
	}
	accountID, active, err := useCase.dependencies.Owners.CurrentAccount(ctx, key.OwnerUserID)
	if err != nil {
		return Principal{}, err
	}
	// A disabled owner, or one who moved to another account, stops all keys at once.
	if !active || accountID != key.AccountID {
		return Principal{}, ErrUnauthenticated
	}
	if err := useCase.dependencies.Repository.TouchLastUsed(ctx, key.ID, now); err != nil && useCase.dependencies.OnTouchFailure != nil {
		useCase.dependencies.OnTouchFailure(err)
	}
	return Principal{KeyID: key.ID, AccountID: key.AccountID, OwnerUserID: key.OwnerUserID, Scopes: key.Scopes}, nil
}
