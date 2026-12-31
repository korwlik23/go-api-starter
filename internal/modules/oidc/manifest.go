// Package oidc is the optional module for signing in through an OpenID Connect
// provider. It is off unless MODULES_ENABLED lists oidc.
package oidc

import "github.com/korwlik23/go-api-starter/internal/modular"

func Manifest() modular.Manifest {
	return modular.Manifest{
		ID: "oidc", Tier: modular.TierOptional, Disableable: true,
		Dependencies:         []string{"identity", "authorization", "audit"},
		RequiredCapabilities: []string{"identity.sessions", "authorization.evaluate", "audit.append", "database.sql"},
		ProvidedCapabilities: []string{"oidc.login"},
		Permissions:          Permissions(),
		Routes: []modular.Route{
			{Method: "GET", Path: "/api/v1/auth/oidc/providers"},
			{Method: "POST", Path: "/api/v1/auth/oidc/:provider/start"},
			{Method: "POST", Path: "/api/v1/auth/oidc/:provider/callback"},
			{Method: "GET", Path: "/api/v1/users/:user_id/oidc-identities", Permission: PermissionIdentitiesReadSystem},
			{Method: "POST", Path: "/api/v1/users/:user_id/oidc-identities", Permission: PermissionIdentitiesManageSystem},
			{Method: "DELETE", Path: "/api/v1/users/:user_id/oidc-identities/:identity_id", Permission: PermissionIdentitiesManageSystem},
		},
		Migrations: modular.SQLMigrations(),
		Health:     []modular.HealthContributor{{ID: "oidc.login", Critical: false}},
	}
}
