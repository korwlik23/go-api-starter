package app

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	oidcmodule "github.com/korwlik23/go-api-starter/internal/modules/oidc"
	oidcgorm "github.com/korwlik23/go-api-starter/internal/modules/oidc/adapters/gorm"
	oidcprovider "github.com/korwlik23/go-api-starter/internal/modules/oidc/adapters/provider"
	oidcapp "github.com/korwlik23/go-api-starter/internal/modules/oidc/application"
	oidcports "github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
	oidchttp "github.com/korwlik23/go-api-starter/internal/modules/oidc/transport/http"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	"github.com/korwlik23/go-api-starter/internal/platform/telemetry"
)

type oidcRuntime struct {
	login       *oidchttp.LoginHandler
	links       *oidchttp.LinksHandler
	readGuard   gin.HandlerFunc
	manageGuard gin.HandlerFunc
}

// buildOIDCRuntime is called only when MODULES_ENABLED lists oidc. Providers
// are contacted at the first sign-in, so one that is down does not stop the API.
func buildOIDCRuntime(
	cfg config.Config, authorization authorizationRuntime, identity identityRuntime,
	metrics *telemetry.Metrics, logger *slog.Logger,
) (oidcRuntime, error) {
	configured, err := config.ParseOIDCProviders(cfg.OIDC)
	if err != nil {
		return oidcRuntime{}, err
	}
	settings := make([]oidcprovider.Settings, 0, len(configured))
	for _, item := range configured {
		settings = append(settings, oidcprovider.Settings{
			ID: item.ID, Issuer: item.Issuer, ClientID: item.ClientID, ClientSecret: item.ClientSecret,
		})
	}
	client, err := oidcprovider.NewClient()
	if err != nil {
		return oidcRuntime{}, err
	}
	remote, err := oidcprovider.New(settings, client, time.Now)
	if err != nil {
		return oidcRuntime{}, err
	}
	return newOIDCRuntime(cfg, configured, remote, authorization, identity, metrics, logger)
}

func newOIDCRuntime(
	cfg config.Config, configured []config.OIDCProvider, remote oidcports.Provider,
	authorization authorizationRuntime, identity identityRuntime, metrics *telemetry.Metrics, logger *slog.Logger,
) (oidcRuntime, error) {
	fail := func(err error) (oidcRuntime, error) { return oidcRuntime{}, err }
	providers := make([]oidcapp.Provider, 0, len(configured))
	for _, item := range configured {
		providers = append(providers, oidcapp.Provider{ID: item.ID, Name: item.Name, Issuer: item.Issuer})
	}
	attempts, err := oidcgorm.NewAttempts(authorization.transactions)
	if err != nil {
		return fail(err)
	}
	identities, err := oidcgorm.NewIdentities(authorization.transactions)
	if err != nil {
		return fail(err)
	}
	// The session pepper with a domain of its own for each derived value.
	codecs := make([]*platformcrypto.TokenCodec, 0, 3)
	for _, domain := range []string{"oidc.state.v1", "oidc.nonce.v1", "oidc.verifier.v1"} {
		codec, err := platformcrypto.NewTokenCodec([]byte(cfg.Session.TokenPepper), domain)
		if err != nil {
			return fail(err)
		}
		codecs = append(codecs, codec)
	}
	users, auditor := oidcUsers{users: identity.users}, oidcAuditor{appender: authorization.auditor}
	login, err := oidcapp.NewLogin(oidcapp.LoginDependencies{
		Providers: providers, Remote: remote, Attempts: attempts, Identities: identities, Users: users,
		Sessions:     oidcSessions{users: identity.users, flow: identity.signIn},
		Transactions: authorization.transactions, Auditor: auditor,
		States: codecs[0], Nonces: codecs[1], Verifiers: codecs[2], NewID: newRuntimeID, Now: time.Now,
		AdminOrigin: cfg.Origins.Admin.String(), LinkByEmail: cfg.OIDC.LinkByEmail,
	})
	if err != nil {
		return fail(err)
	}
	links, err := oidcapp.NewLinks(oidcapp.LinksDependencies{
		Providers: providers, Identities: identities, Users: users,
		Transactions: authorization.transactions, Auditor: auditor, NewID: newRuntimeID, Now: time.Now,
	})
	if err != nil {
		return fail(err)
	}
	var runtime oidcRuntime
	if runtime.login, err = oidchttp.NewLoginHandler(oidchttp.LoginHandlerDependencies{
		Login: login, WriteCookie: identity.writeCookie, Logger: logger,
		OnRefused: func() { metrics.AuthFailure(telemetry.AuthOIDC) },
	}); err != nil {
		return fail(err)
	}
	if runtime.links, err = oidchttp.NewLinksHandler(links); err != nil {
		return fail(err)
	}
	if runtime.readGuard, err = newPermissionGuard(
		authorization.accounts, authorization.evaluator, oidcmodule.PermissionIdentitiesReadSystem, nil,
	); err != nil {
		return fail(err)
	}
	if runtime.manageGuard, err = newPermissionGuard(
		authorization.accounts, authorization.evaluator, oidcmodule.PermissionIdentitiesManageSystem, nil,
	); err != nil {
		return fail(err)
	}
	return runtime, nil
}
