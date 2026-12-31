// Package application signs people in through a provider and manages the links.
package application

import (
	"context"
	"errors"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/oidc/domain"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
)

var (
	ErrInvalidDependencies = errors.New("oidc: invalid dependencies")
	ErrUnknownProvider     = errors.New("oidc: unknown provider")
	// ErrInvalidLogin covers every answer that does not belong to a started sign-in.
	ErrInvalidLogin = errors.New("oidc: invalid login")
	// ErrNoAccount: the person is known to the provider but not here.
	ErrNoAccount = errors.New("oidc: no account for this identity")
)

// Provider is a configured provider as the use cases know it.
type Provider struct {
	ID     string
	Name   string
	Issuer string
}

type User struct {
	ID string
	// Active is false for disabled users and for ones that never finished signing up.
	Active bool
}

type Users interface {
	ByID(ctx context.Context, id string) (User, error)
	ByEmail(ctx context.Context, email string) (User, error)
}

// SignedIn is what the browser needs to go on; ChallengeID is set while MFA is pending.
type SignedIn struct {
	SessionToken string
	CSRFToken    string
	ChallengeID  string
}

// Sessions gives the anonymous session of the browser to the user.
type Sessions interface {
	SignIn(ctx context.Context, userID string, sessionHash [32]byte) (SignedIn, error)
}

type LinkMethod string

const (
	LinkedByEmail LinkMethod = "email"
	LinkedByAdmin LinkMethod = "admin"
)

type LinkEvent struct {
	Linked      bool
	Method      LinkMethod
	ActorUserID string
	Identity    domain.Identity
	RequestID   string
}

type Auditor interface {
	RecordLink(ctx context.Context, event LinkEvent) error
}

type Transactions interface {
	WithinTransaction(ctx context.Context, operation func(context.Context) error) error
}

// States creates the state value and its stored hash.
type States interface {
	Generate() (platformcrypto.OpaqueToken, error)
	Hash(raw string) [32]byte
}

// Hasher derives a value only this service can compute from the state, so the
// nonce and the PKCE verifier need no storage.
type Hasher interface {
	Hash(raw string) [32]byte
}

type (
	Clock       func() time.Time
	IDGenerator func() (string, error)
)
