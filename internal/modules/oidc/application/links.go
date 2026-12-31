package application

import (
	"context"

	"github.com/korwlik23/go-api-starter/internal/modules/oidc/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
)

type LinksDependencies struct {
	Providers    []Provider
	Identities   ports.Identities
	Users        Users
	Transactions Transactions
	Auditor      Auditor
	NewID        IDGenerator
	Now          Clock
}

// Links lets an administrator see and change who can sign in as a user.
type Links struct{ dependencies LinksDependencies }

func NewLinks(dependencies LinksDependencies) (*Links, error) {
	if dependencies.Identities == nil || dependencies.Users == nil || dependencies.Transactions == nil ||
		dependencies.Auditor == nil || dependencies.NewID == nil || dependencies.Now == nil {
		return nil, ErrInvalidDependencies
	}
	return &Links{dependencies: dependencies}, nil
}

func (links *Links) List(ctx context.Context, userID string) ([]domain.Identity, error) {
	if _, err := links.dependencies.Users.ByID(ctx, userID); err != nil {
		return nil, err
	}
	return links.dependencies.Identities.ListForUser(ctx, userID)
}

type LinkCommand struct {
	ActorUserID string
	UserID      string
	Provider    string
	Subject     string
	RequestID   string
}

func (links *Links) Link(ctx context.Context, command LinkCommand) (domain.Identity, error) {
	if !domain.ValidSubject(command.Subject) {
		return domain.Identity{}, domain.ErrInvalidSubject
	}
	issuer := ""
	for _, provider := range links.dependencies.Providers {
		if provider.ID == command.Provider {
			issuer = provider.Issuer
		}
	}
	if issuer == "" {
		return domain.Identity{}, ErrUnknownProvider
	}
	if _, err := links.dependencies.Users.ByID(ctx, command.UserID); err != nil {
		return domain.Identity{}, err
	}
	id, err := links.dependencies.NewID()
	if err != nil {
		return domain.Identity{}, err
	}
	identity := domain.Identity{
		ID: id, UserID: command.UserID, Provider: command.Provider, Issuer: issuer,
		Subject: command.Subject, CreatedAt: links.dependencies.Now().UTC(),
	}
	err = links.dependencies.Transactions.WithinTransaction(ctx, func(ctx context.Context) error {
		if err := links.dependencies.Identities.Create(ctx, identity); err != nil {
			return err
		}
		return links.record(ctx, true, command.ActorUserID, identity, command.RequestID)
	})
	return identity, err
}

type UnlinkCommand struct {
	ActorUserID string
	UserID      string
	IdentityID  string
	RequestID   string
}

func (links *Links) Unlink(ctx context.Context, command UnlinkCommand) error {
	return links.dependencies.Transactions.WithinTransaction(ctx, func(ctx context.Context) error {
		identity, err := links.dependencies.Identities.Delete(ctx, command.UserID, command.IdentityID)
		if err != nil {
			return err
		}
		return links.record(ctx, false, command.ActorUserID, identity, command.RequestID)
	})
}

func (links *Links) record(ctx context.Context, linked bool, actor string, identity domain.Identity, requestID string) error {
	return links.dependencies.Auditor.RecordLink(ctx, LinkEvent{
		Linked: linked, Method: LinkedByAdmin, ActorUserID: actor, Identity: identity, RequestID: requestID,
	})
}
