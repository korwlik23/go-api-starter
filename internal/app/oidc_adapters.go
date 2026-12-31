package app

import (
	"context"
	"errors"

	auditapp "github.com/korwlik23/go-api-starter/internal/modules/audit/application"
	auditdomain "github.com/korwlik23/go-api-starter/internal/modules/audit/domain"
	authapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/auth"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	identityports "github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	oidcapp "github.com/korwlik23/go-api-starter/internal/modules/oidc/application"
	oidcports "github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
)

// Adapters that give the oidc module users, sessions and audit without it
// importing them.

type oidcUserReader interface {
	FindByID(ctx context.Context, userID string) (identitydomain.User, error)
	FindByNormalizedEmail(ctx context.Context, email string) (identitydomain.User, error)
}

type oidcUsers struct{ users oidcUserReader }

func (adapter oidcUsers) ByID(ctx context.Context, id string) (oidcapp.User, error) {
	return oidcUser(adapter.users.FindByID(ctx, id))
}

func (adapter oidcUsers) ByEmail(ctx context.Context, email string) (oidcapp.User, error) {
	return oidcUser(adapter.users.FindByNormalizedEmail(ctx, email))
}

func oidcUser(user identitydomain.User, err error) (oidcapp.User, error) {
	if errors.Is(err, identityports.ErrUserNotFound) {
		return oidcapp.User{}, oidcports.ErrUnknownUser
	}
	if err != nil {
		return oidcapp.User{}, err
	}
	return oidcapp.User{ID: user.ID, Active: user.Status == identitydomain.UserStatusActive}, nil
}

type oidcSessions struct {
	users oidcUserReader
	flow  *authapp.LoginFlow
}

func (sessions oidcSessions) SignIn(ctx context.Context, userID string, sessionHash [32]byte) (oidcapp.SignedIn, error) {
	user, err := sessions.users.FindByID(ctx, userID)
	if err != nil {
		return oidcapp.SignedIn{}, err
	}
	result, err := sessions.flow.SignIn(ctx, user, identitydomain.TokenHash(sessionHash))
	if err != nil {
		return oidcapp.SignedIn{}, err
	}
	return oidcapp.SignedIn{SessionToken: result.SessionToken, CSRFToken: result.CSRFToken, ChallengeID: result.ChallengeID}, nil
}

type oidcAuditor struct{ appender authorizationAuditAppender }

func (auditor oidcAuditor) RecordLink(ctx context.Context, event oidcapp.LinkEvent) error {
	if auditor.appender == nil || event.ActorUserID == "" || event.Identity.ID == "" {
		return ErrInvalidAuthorizationAuditAdapter
	}
	action := "oidc.identity.linked"
	if !event.Linked {
		action = "oidc.identity.unlinked"
	}
	_, err := auditor.appender.Execute(ctx, auditapp.AppendCommand{
		Scope: auditdomain.ScopeSystem, Actor: auditdomain.Actor{Type: auditdomain.ActorUser, ID: event.ActorUserID},
		Action: action, RequestID: event.RequestID,
		Data: map[string]any{
			"identity_id": event.Identity.ID, "provider": event.Identity.Provider,
			"target_user_id": event.Identity.UserID, "method": string(event.Method),
		},
	})
	return err
}
