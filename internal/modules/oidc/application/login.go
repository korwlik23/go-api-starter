package application

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/oidc/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
)

const (
	AttemptTTL       = 10 * time.Minute
	maximumCodeSize  = 4096
	maximumStateSize = 128
)

type LoginDependencies struct {
	Providers    []Provider
	Remote       ports.Provider
	Attempts     ports.Attempts
	Identities   ports.Identities
	Users        Users
	Sessions     Sessions
	Transactions Transactions
	Auditor      Auditor
	States       States
	Nonces       Hasher
	Verifiers    Hasher
	NewID        IDGenerator
	Now          Clock
	// AdminOrigin is where the provider sends the browser back to.
	AdminOrigin string
	LinkByEmail bool
}

type Login struct{ dependencies LoginDependencies }

func NewLogin(dependencies LoginDependencies) (*Login, error) {
	if dependencies.Remote == nil || dependencies.Attempts == nil || dependencies.Identities == nil ||
		dependencies.Users == nil || dependencies.Sessions == nil || dependencies.Transactions == nil ||
		dependencies.Auditor == nil || dependencies.States == nil || dependencies.Nonces == nil ||
		dependencies.Verifiers == nil || dependencies.NewID == nil || dependencies.Now == nil ||
		dependencies.AdminOrigin == "" {
		return nil, ErrInvalidDependencies
	}
	return &Login{dependencies: dependencies}, nil
}

func (login *Login) Providers() []Provider {
	return append([]Provider{}, login.dependencies.Providers...)
}

// Start remembers the attempt for this browser session and returns the address
// of the provider's sign-in page.
func (login *Login) Start(ctx context.Context, providerID string, sessionHash [32]byte) (string, error) {
	provider, err := login.provider(providerID)
	if err != nil {
		return "", err
	}
	state, err := login.dependencies.States.Generate()
	if err != nil {
		return "", err
	}
	challenge := sha256.Sum256([]byte(login.verifier(state.Raw)))
	address, err := login.dependencies.Remote.AuthorizationURL(ctx, ports.AuthorizationRequest{
		Provider: provider.ID, RedirectURI: login.redirectURI(provider.ID), State: state.Raw,
		Nonce: login.nonce(state.Raw), CodeChallenge: base64.RawURLEncoding.EncodeToString(challenge[:]),
	})
	if err != nil {
		return "", err
	}
	now := login.dependencies.Now().UTC()
	err = login.dependencies.Attempts.Save(ctx, ports.Attempt{
		StateHash: state.Hash, SessionHash: sessionHash, Provider: provider.ID, ExpiresAt: now.Add(AttemptTTL),
	}, now)
	if err != nil {
		return "", err
	}
	return address, nil
}

type CompleteCommand struct {
	Provider    string
	Code        string
	State       string
	SessionHash [32]byte
	RequestID   string
}

// Complete finishes a sign-in started by the same browser session. A state
// works once, whatever the outcome. No account is ever created here.
func (login *Login) Complete(ctx context.Context, command CompleteCommand) (SignedIn, error) {
	provider, err := login.provider(command.Provider)
	if err != nil {
		return SignedIn{}, err
	}
	if command.Code == "" || len(command.Code) > maximumCodeSize || command.State == "" || len(command.State) > maximumStateSize {
		return SignedIn{}, ErrInvalidLogin
	}
	attempt, err := login.dependencies.Attempts.Consume(ctx, login.dependencies.States.Hash(command.State))
	if errors.Is(err, ports.ErrNotFound) {
		return SignedIn{}, ErrInvalidLogin
	}
	if err != nil {
		return SignedIn{}, err
	}
	if attempt.Provider != provider.ID || !login.dependencies.Now().Before(attempt.ExpiresAt) ||
		subtle.ConstantTimeCompare(attempt.SessionHash[:], command.SessionHash[:]) != 1 {
		return SignedIn{}, ErrInvalidLogin
	}
	claims, err := login.dependencies.Remote.Exchange(ctx, ports.CodeExchange{
		Provider: provider.ID, RedirectURI: login.redirectURI(provider.ID), Code: command.Code,
		CodeVerifier: login.verifier(command.State), Nonce: login.nonce(command.State),
	})
	if errors.Is(err, ports.ErrRejected) {
		return SignedIn{}, fmt.Errorf("%w: %w", ErrInvalidLogin, err)
	}
	if err != nil {
		return SignedIn{}, err
	}
	if claims.Issuer != provider.Issuer || !domain.ValidSubject(claims.Subject) {
		return SignedIn{}, ErrInvalidLogin
	}
	identity, err := login.dependencies.Identities.Find(ctx, claims.Issuer, claims.Subject)
	if errors.Is(err, ports.ErrNotFound) {
		identity, err = login.linkByEmail(ctx, provider, claims, command.RequestID)
	}
	if err != nil {
		return SignedIn{}, err
	}
	user, err := login.dependencies.Users.ByID(ctx, identity.UserID)
	if errors.Is(err, ports.ErrUnknownUser) || (err == nil && !user.Active) {
		return SignedIn{}, ErrNoAccount
	}
	if err != nil {
		return SignedIn{}, err
	}
	if err := login.dependencies.Identities.TouchLogin(ctx, identity.ID, login.dependencies.Now().UTC()); err != nil {
		return SignedIn{}, err
	}
	return login.dependencies.Sessions.SignIn(ctx, user.ID, command.SessionHash)
}

// linkByEmail claims the active account with the address the provider verified.
func (login *Login) linkByEmail(ctx context.Context, provider Provider, claims domain.Claims, requestID string) (domain.Identity, error) {
	if !login.dependencies.LinkByEmail || !claims.EmailVerified || strings.TrimSpace(claims.Email) == "" {
		return domain.Identity{}, ErrNoAccount
	}
	user, err := login.dependencies.Users.ByEmail(ctx, claims.Email)
	if errors.Is(err, ports.ErrUnknownUser) || (err == nil && !user.Active) {
		return domain.Identity{}, ErrNoAccount
	}
	if err != nil {
		return domain.Identity{}, err
	}
	id, err := login.dependencies.NewID()
	if err != nil {
		return domain.Identity{}, err
	}
	identity := domain.Identity{
		ID: id, UserID: user.ID, Provider: provider.ID, Issuer: claims.Issuer, Subject: claims.Subject,
		CreatedAt: login.dependencies.Now().UTC(),
	}
	err = login.dependencies.Transactions.WithinTransaction(ctx, func(ctx context.Context) error {
		if err := login.dependencies.Identities.Create(ctx, identity); err != nil {
			return err
		}
		return login.dependencies.Auditor.RecordLink(ctx, LinkEvent{
			Linked: true, Method: LinkedByEmail, ActorUserID: user.ID, Identity: identity, RequestID: requestID,
		})
	})
	// Another person of this provider holds the account: an address that moved
	// to somebody else must not take it over.
	if errors.Is(err, ports.ErrAlreadyLinked) {
		return domain.Identity{}, ErrNoAccount
	}
	return identity, err
}

func (login *Login) provider(id string) (Provider, error) {
	for _, provider := range login.dependencies.Providers {
		if provider.ID == id {
			return provider, nil
		}
	}
	return Provider{}, ErrUnknownProvider
}

func (login *Login) redirectURI(providerID string) string {
	return login.dependencies.AdminOrigin + "/login/oidc/" + providerID
}

func (login *Login) nonce(state string) string {
	value := login.dependencies.Nonces.Hash(state)
	return base64.RawURLEncoding.EncodeToString(value[:])
}

func (login *Login) verifier(state string) string {
	value := login.dependencies.Verifiers.Hash(state)
	return base64.RawURLEncoding.EncodeToString(value[:])
}
