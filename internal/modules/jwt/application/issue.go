package application

import (
	"context"
	"slices"

	"github.com/korwlik23/go-api-starter/internal/modules/jwt/domain"
)

const maximumScopes = 256

type IssueDependencies struct {
	Users  Users
	Grants Grants
	Signer Signer
	NewID  IDGenerator
	Now    Clock
	// Withheld never enter a token, whoever asks.
	Withheld []string
}

type Issue struct{ dependencies IssueDependencies }

func NewIssue(dependencies IssueDependencies) (*Issue, error) {
	if dependencies.Users == nil || dependencies.Grants == nil || dependencies.Signer == nil ||
		dependencies.NewID == nil || dependencies.Now == nil || len(dependencies.Withheld) == 0 {
		return nil, ErrInvalidDependencies
	}
	return &Issue{dependencies: dependencies}, nil
}

type IssueCommand struct {
	UserID string
	// Limit holds the scopes of the API key that asks; Limited is false for a session.
	Limit   []string
	Limited bool
	// Requested narrows the token; empty means everything the caller may pass on.
	Requested []string
}

type Issued struct {
	Raw   string
	Token domain.Token
}

// Execute lists every permission in the token, so what it may do is fixed when
// it is issued and can only shrink until it expires.
func (issue *Issue) Execute(ctx context.Context, command IssueCommand) (Issued, error) {
	if command.UserID == "" || len(command.Requested) > maximumScopes {
		return Issued{}, ErrInvalidRequest
	}
	user, err := issue.dependencies.Users.Current(ctx, command.UserID)
	if err != nil {
		return Issued{}, err
	}
	if !user.Active {
		return Issued{}, ErrUnauthenticated
	}
	granted, err := issue.dependencies.Grants.Granted(ctx, command.UserID)
	if err != nil {
		return Issued{}, err
	}
	scopes := slices.DeleteFunc(slices.Clone(granted), func(scope string) bool {
		return slices.Contains(issue.dependencies.Withheld, scope) || (command.Limited && !slices.Contains(command.Limit, scope))
	})
	if len(command.Requested) > 0 {
		for _, scope := range command.Requested {
			if !slices.Contains(scopes, scope) {
				return Issued{}, ErrScopeNotGranted
			}
		}
		scopes = slices.Clone(command.Requested)
	}
	if len(scopes) == 0 {
		return Issued{}, ErrScopeNotGranted
	}
	slices.Sort(scopes)
	id, err := issue.dependencies.NewID()
	if err != nil {
		return Issued{}, err
	}
	now := issue.dependencies.Now().UTC()
	token := domain.Token{
		ID: id, UserID: command.UserID, AuthorizationVersion: user.AuthorizationVersion,
		Scopes: slices.Compact(scopes), IssuedAt: now, ExpiresAt: now.Add(domain.Lifetime),
	}
	raw, err := issue.dependencies.Signer.Sign(token)
	if err != nil {
		return Issued{}, err
	}
	return Issued{Raw: raw, Token: token}, nil
}
