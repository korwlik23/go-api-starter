package application

import (
	"context"

	"github.com/korwlik23/go-api-starter/internal/modules/jwt/domain"
)

type Authenticate struct {
	verifier Verifier
	users    Users
	now      Clock
}

func NewAuthenticate(verifier Verifier, users Users, now Clock) (*Authenticate, error) {
	if verifier == nil || users == nil || now == nil {
		return nil, ErrInvalidDependencies
	}
	return &Authenticate{verifier: verifier, users: users, now: now}, nil
}

// Execute accepts a token only while its user is as they were when it was issued.
func (authenticate *Authenticate) Execute(ctx context.Context, raw string) (domain.Token, error) {
	token, err := authenticate.verifier.Verify(raw, authenticate.now())
	if err != nil {
		return domain.Token{}, ErrUnauthenticated
	}
	user, err := authenticate.users.Current(ctx, token.UserID)
	if err != nil {
		return domain.Token{}, err
	}
	if !user.Active || user.AuthorizationVersion != token.AuthorizationVersion {
		return domain.Token{}, ErrUnauthenticated
	}
	return token, nil
}
