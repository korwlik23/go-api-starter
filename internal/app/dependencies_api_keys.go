package app

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	apikeysmodule "github.com/korwlik23/go-api-starter/internal/modules/api_keys"
	apikeysgorm "github.com/korwlik23/go-api-starter/internal/modules/api_keys/adapters/gorm"
	apikeysapp "github.com/korwlik23/go-api-starter/internal/modules/api_keys/application"
	apikeyshttp "github.com/korwlik23/go-api-starter/internal/modules/api_keys/transport/http"
	authorizationgorm "github.com/korwlik23/go-api-starter/internal/modules/authorization/adapters/gorm"
	identitygorm "github.com/korwlik23/go-api-starter/internal/modules/identity/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	gormdb "gorm.io/gorm"
)

const apiKeySecretDomain = "api_keys.secret.v1"

type apiKeysRuntime struct {
	handler     *apikeyshttp.Handler
	readGuard   gin.HandlerFunc
	manageGuard gin.HandlerFunc
	keys        *apikeysapp.AuthenticateKey
}

// buildAPIKeysRuntime is called only when MODULES_ENABLED lists api_keys.
func buildAPIKeysRuntime(db *gormdb.DB, cfg config.Config, authorization authorizationRuntime, logger *slog.Logger) (apiKeysRuntime, error) {
	repository, err := apikeysgorm.NewRepositoryWithDependencies(authorization.transactions)
	if err != nil {
		return apiKeysRuntime{}, err
	}
	// The session pepper with its own domain: key hashes cannot be confused
	// with session token hashes even though they share the secret.
	secrets, err := platformcrypto.NewTokenCodec([]byte(cfg.Session.TokenPepper), apiKeySecretDomain)
	if err != nil {
		return apiKeysRuntime{}, err
	}
	users, err := identitygorm.NewUserRepository(db)
	if err != nil {
		return apiKeysRuntime{}, err
	}
	grants, err := authorizationgorm.NewPermissionRepository(db)
	if err != nil {
		return apiKeysRuntime{}, err
	}
	owners := apiKeyOwners{users: users, accounts: authorization.accounts}
	auditor := apiKeyAuditor{appender: authorization.auditor}
	create, err := apikeysapp.NewCreateKey(apikeysapp.CreateKeyDependencies{
		Repository: repository, Transactions: authorization.transactions, Permissions: apiKeyGrantedPermissions{grants: grants},
		Auditor: auditor, Secrets: secrets, NewID: newRuntimeID, Now: time.Now,
	})
	if err != nil {
		return apiKeysRuntime{}, err
	}
	list, err := apikeysapp.NewListKeys(repository)
	if err != nil {
		return apiKeysRuntime{}, err
	}
	revoke, err := apikeysapp.NewRevokeKey(apikeysapp.RevokeKeyDependencies{
		Repository: repository, Transactions: authorization.transactions, Auditor: auditor, Now: time.Now,
	})
	if err != nil {
		return apiKeysRuntime{}, err
	}
	keys, err := apikeysapp.NewAuthenticateKey(apikeysapp.AuthenticateKeyDependencies{
		Repository: repository, Secrets: secrets, Owners: owners, Now: time.Now,
		OnTouchFailure: func(err error) { logger.Warn("api key last-used update failed", slog.String("error", err.Error())) },
	})
	if err != nil {
		return apiKeysRuntime{}, err
	}
	handler, err := apikeyshttp.NewHandler(apikeyshttp.HandlerDependencies{Create: create, List: list, Revoke: revoke, Accounts: owners})
	if err != nil {
		return apiKeysRuntime{}, err
	}
	readGuard, err := newPermissionGuard(authorization.accounts, authorization.evaluator, apikeysmodule.PermissionReadOwn, currentPrincipalResourceID)
	if err != nil {
		return apiKeysRuntime{}, err
	}
	manageGuard, err := newPermissionGuard(authorization.accounts, authorization.evaluator, apikeysmodule.PermissionManageOwn, currentPrincipalResourceID)
	if err != nil {
		return apiKeysRuntime{}, err
	}
	return apiKeysRuntime{handler: handler, readGuard: readGuard, manageGuard: manageGuard, keys: keys}, nil
}

// withAPIKeyAuthentication lets every protected route also accept a bearer
// API key, and relaxes CSRF only for bearer requests without a session cookie.
func withAPIKeyAuthentication(identity identityRuntime, runtime apiKeysRuntime, cookieName string, logger *slog.Logger) (identityRuntime, error) {
	authenticate, err := apikeyshttp.NewBearerAuthentication(apikeyshttp.BearerAuthenticationConfig{
		Sessions: identity.authenticate, CookieName: cookieName, Keys: runtime.keys, Logger: logger,
	})
	if err != nil {
		return identityRuntime{}, err
	}
	identity.authenticate = authenticate
	identity.csrf = identity.csrfAllowingBearer
	return identity, nil
}
