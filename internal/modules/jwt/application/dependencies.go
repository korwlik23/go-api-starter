// Package application issues access tokens and checks presented ones.
package application

import (
	"context"
	"errors"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/jwt/domain"
)

var (
	ErrInvalidDependencies = errors.New("jwt: invalid dependencies")
	ErrScopeNotGranted     = errors.New("jwt: scope not granted")
	ErrInvalidRequest      = errors.New("jwt: invalid request")
	// ErrUnauthenticated is the only answer to a token that is not accepted.
	ErrUnauthenticated = errors.New("jwt: unauthenticated")
)

type User struct {
	Active               bool
	AuthorizationVersion int64
}

// Users returns an inactive user for one that does not exist.
type Users interface {
	Current(ctx context.Context, userID string) (User, error)
}

type Grants interface {
	Granted(ctx context.Context, userID string) ([]string, error)
}

type Signer interface {
	Sign(token domain.Token) (string, error)
}

// Verifier checks the signature, issuer, audience and times of a token.
type Verifier interface {
	Verify(raw string, now time.Time) (domain.Token, error)
}

type (
	Clock       func() time.Time
	IDGenerator func() (string, error)
)
