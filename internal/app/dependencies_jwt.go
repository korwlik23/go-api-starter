package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	authorizationgorm "github.com/korwlik23/go-api-starter/internal/modules/authorization/adapters/gorm"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	identityports "github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	jwtmodule "github.com/korwlik23/go-api-starter/internal/modules/jwt"
	jwtsigner "github.com/korwlik23/go-api-starter/internal/modules/jwt/adapters/signer"
	jwtapp "github.com/korwlik23/go-api-starter/internal/modules/jwt/application"
	jwthttp "github.com/korwlik23/go-api-starter/internal/modules/jwt/transport/http"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	gormdb "gorm.io/gorm"
)

type jwtRuntime struct {
	tokens       *jwthttp.TokenHandler
	issueGuard   gin.HandlerFunc
	issueLimit   gin.HandlerFunc
	authenticate *jwtapp.Authenticate
}

type jwtUsers struct{ users apiKeyUserReader }

func (adapter jwtUsers) Current(ctx context.Context, userID string) (jwtapp.User, error) {
	user, err := adapter.users.FindByID(ctx, userID)
	if errors.Is(err, identityports.ErrUserNotFound) {
		return jwtapp.User{}, nil
	}
	if err != nil {
		return jwtapp.User{}, err
	}
	return jwtapp.User{Active: user.Status == identitydomain.UserStatusActive, AuthorizationVersion: user.AuthorizationVersion}, nil
}

type jwtGrants struct {
	accounts apiKeyAccountResolver
	grants   apiKeyGrantedPermissions
}

func (adapter jwtGrants) Granted(ctx context.Context, userID string) ([]string, error) {
	resolved, err := adapter.accounts.Execute(ctx, userID)
	if err != nil {
		return nil, err
	}
	return adapter.grants.GrantedPermissions(ctx, userID, resolved.Account.ID)
}

// buildJWTRuntime is called only when MODULES_ENABLED lists jwt.
func buildJWTRuntime(
	db *gormdb.DB, cfg config.Config, authorization authorizationRuntime, identity identityRuntime, issueLimit gin.HandlerFunc,
) (jwtRuntime, error) {
	keyring, err := config.ParseJWTKeyring(cfg.JWT.ActiveKeyVersion, cfg.JWT.SigningKeys)
	if err != nil {
		return jwtRuntime{}, err
	}
	signer, err := jwtsigner.New(keyring, cfg.Origins.API.String())
	if err != nil {
		return jwtRuntime{}, err
	}
	grants, err := authorizationgorm.NewPermissionRepository(db)
	if err != nil {
		return jwtRuntime{}, err
	}
	users := jwtUsers{users: identity.users}
	issue, err := jwtapp.NewIssue(jwtapp.IssueDependencies{
		Users: users, Grants: jwtGrants{accounts: authorization.accounts, grants: apiKeyGrantedPermissions{grants: grants}},
		Signer: signer, NewID: newRuntimeID, Now: time.Now, Withheld: []string{jwtmodule.PermissionIssueOwn},
	})
	if err != nil {
		return jwtRuntime{}, err
	}
	authenticate, err := jwtapp.NewAuthenticate(signer, users, time.Now)
	if err != nil {
		return jwtRuntime{}, err
	}
	tokens, err := jwthttp.NewTokenHandler(issue, signer.PublicKeys())
	if err != nil {
		return jwtRuntime{}, err
	}
	guard, err := newPermissionGuard(authorization.accounts, authorization.evaluator, jwtmodule.PermissionIssueOwn, currentPrincipalResourceID)
	if err != nil {
		return jwtRuntime{}, err
	}
	return jwtRuntime{tokens: tokens, issueGuard: guard, issueLimit: issueLimit, authenticate: authenticate}, nil
}

// withAccessTokens lets every protected route also accept an access token. It
// wraps whatever authentication there is, API keys included.
func withAccessTokens(identity identityRuntime, runtime jwtRuntime, logger *slog.Logger) (identityRuntime, error) {
	authenticate, err := jwthttp.NewBearerAuthentication(jwthttp.BearerAuthenticationConfig{
		Next: identity.authenticate, CookieName: identity.cookieName, Tokens: runtime.authenticate, Logger: logger,
	})
	if err != nil {
		return identityRuntime{}, err
	}
	identity.authenticate = authenticate
	identity.csrf = identity.csrfAllowingBearer
	return identity, nil
}
