package app

import (
	"context"
	"errors"

	accountsapp "github.com/korwlik23/go-api-starter/internal/modules/accounts/application"
	accountsports "github.com/korwlik23/go-api-starter/internal/modules/accounts/ports"
	apikeysapp "github.com/korwlik23/go-api-starter/internal/modules/api_keys/application"
	auditapp "github.com/korwlik23/go-api-starter/internal/modules/audit/application"
	auditdomain "github.com/korwlik23/go-api-starter/internal/modules/audit/domain"
	authorizationports "github.com/korwlik23/go-api-starter/internal/modules/authorization/ports"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	identityports "github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
)

// Adapters that give the api_keys module what it needs from identity,
// accounts, authorization and audit without importing them.

type apiKeyUserReader interface {
	FindByID(ctx context.Context, userID string) (identitydomain.User, error)
}

type apiKeyAccountResolver interface {
	Execute(ctx context.Context, userID string) (accountsports.ResolvedAccount, error)
}

type apiKeyOwners struct {
	users    apiKeyUserReader
	accounts apiKeyAccountResolver
}

// CurrentAccount reports a disabled or deleted user, or one with no usable
// account, as inactive. Only unexpected storage errors come back as errors.
func (owners apiKeyOwners) CurrentAccount(ctx context.Context, userID string) (string, bool, error) {
	user, err := owners.users.FindByID(ctx, userID)
	if errors.Is(err, identityports.ErrUserNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if user.Status != identitydomain.UserStatusActive {
		return "", false, nil
	}
	resolved, err := owners.accounts.Execute(ctx, userID)
	if errors.Is(err, accountsapp.ErrAccountResolutionDenied) || errors.Is(err, accountsports.ErrAccountNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return resolved.Account.ID, true, nil
}

type apiKeyGrantReader interface {
	EffectiveGrants(ctx context.Context, userID, accountID string) ([]authorizationports.EffectiveGrant, error)
}

type apiKeyGrantedPermissions struct{ grants apiKeyGrantReader }

func (adapter apiKeyGrantedPermissions) GrantedPermissions(ctx context.Context, userID, accountID string) ([]string, error) {
	grants, err := adapter.grants.EffectiveGrants(ctx, userID, accountID)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(grants))
	for _, grant := range grants {
		keys = append(keys, grant.Key.String())
	}
	return keys, nil
}

const maxAuditedScopes = 32

type apiKeyAuditor struct{ appender authorizationAuditAppender }

func (auditor apiKeyAuditor) RecordKeyEvent(ctx context.Context, event apikeysapp.KeyAuditEvent) error {
	if auditor.appender == nil || event.AccountID == "" || event.ActorUserID == "" || event.KeyID == "" {
		return ErrInvalidAuthorizationAuditAdapter
	}
	data := map[string]any{"key_id": event.KeyID, "prefix": event.Prefix}
	if event.Scopes != nil {
		// Audit payload arrays hold at most 32 items of type any.
		scopes := make([]any, 0, min(len(event.Scopes), maxAuditedScopes))
		for _, scope := range event.Scopes[:min(len(event.Scopes), maxAuditedScopes)] {
			scopes = append(scopes, scope)
		}
		data["scopes"] = scopes
		data["scope_count"] = len(event.Scopes)
	}
	_, err := auditor.appender.Execute(ctx, auditapp.AppendCommand{
		Scope: auditdomain.ScopeAccount, AccountID: event.AccountID,
		Actor:  auditdomain.Actor{Type: auditdomain.ActorUser, ID: event.ActorUserID},
		Action: event.Action, RequestID: event.RequestID, Data: data,
	})
	return err
}
