// Package api_keys is the optional module for scoped machine credentials.
// It is off unless MODULES_ENABLED lists api_keys.
package api_keys

import "github.com/korwlik23/go-api-starter/internal/modular"

func Manifest() modular.Manifest {
	return modular.Manifest{
		ID: "api_keys", Tier: modular.TierOptional, Disableable: true,
		Dependencies:         []string{"identity", "accounts", "authorization", "audit"},
		RequiredCapabilities: []string{"identity.sessions", "authorization.evaluate", "audit.append", "database.sql"},
		ProvidedCapabilities: []string{"api_keys.bearer"},
		Permissions:          Permissions(),
		Routes: []modular.Route{
			{Method: "GET", Path: "/api/v1/api-keys", Permission: PermissionReadOwn},
			{Method: "POST", Path: "/api/v1/api-keys", Permission: PermissionManageOwn},
			{Method: "DELETE", Path: "/api/v1/api-keys/:key_id", Permission: PermissionManageOwn},
		},
		Migrations: modular.SQLMigrations(),
		Health:     []modular.HealthContributor{{ID: "api_keys.bearer", Critical: false}},
	}
}
