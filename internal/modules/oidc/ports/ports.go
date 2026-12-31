// Package ports lists what the oidc use cases need from the outside.
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/oidc/domain"
)

var (
	ErrNotFound = errors.New("oidc: not found")
	// ErrAlreadyLinked: the person at the provider, or the provider for this
	// user, is linked already.
	ErrAlreadyLinked = errors.New("oidc: already linked")
	ErrUnknownUser   = errors.New("oidc: unknown user")
	// ErrProviderUnavailable: the provider could not be reached or answered nonsense.
	ErrProviderUnavailable = errors.New("oidc: provider unavailable")
	// ErrRejected: the provider or its token did not pass a check.
	ErrRejected = errors.New("oidc: sign-in rejected")
)

// Attempt is a sign-in that was started and not finished. Only hashes are
// stored: the state itself exists in the browser alone.
type Attempt struct {
	StateHash   [32]byte
	SessionHash [32]byte
	Provider    string
	ExpiresAt   time.Time
}

type Attempts interface {
	// Save stores an attempt and removes the ones that expired before now.
	Save(ctx context.Context, attempt Attempt, now time.Time) error
	// Consume returns an attempt once; a second call gets ErrNotFound.
	Consume(ctx context.Context, stateHash [32]byte) (Attempt, error)
}

type Identities interface {
	Find(ctx context.Context, issuer, subject string) (domain.Identity, error)
	ListForUser(ctx context.Context, userID string) ([]domain.Identity, error)
	Create(ctx context.Context, identity domain.Identity) error
	Delete(ctx context.Context, userID, id string) (domain.Identity, error)
	TouchLogin(ctx context.Context, id string, at time.Time) error
}

type AuthorizationRequest struct {
	Provider      string
	RedirectURI   string
	State         string
	Nonce         string
	CodeChallenge string
}

type CodeExchange struct {
	Provider     string
	RedirectURI  string
	Code         string
	CodeVerifier string
	Nonce        string
}

// Provider talks to the identity provider.
type Provider interface {
	AuthorizationURL(ctx context.Context, request AuthorizationRequest) (string, error)
	Exchange(ctx context.Context, exchange CodeExchange) (domain.Claims, error)
}
