// Package feature_flags is the optional module for boolean and percentage
// rollout flags. It is off unless MODULES_ENABLED lists feature_flags.
package feature_flags

import "github.com/korwlik23/go-api-starter/internal/modular"

func Manifest() modular.Manifest {
	return modular.Manifest{
		ID: "feature_flags", Tier: modular.TierOptional, Disableable: true,
		Dependencies:         []string{"authorization", "audit"},
		RequiredCapabilities: []string{"authorization.evaluate", "audit.append", "database.sql"},
		ProvidedCapabilities: []string{"feature_flags.evaluate"},
		Permissions:          Permissions(),
		Routes: []modular.Route{
			{Method: "GET", Path: "/api/v1/feature-flags", Permission: PermissionReadSystem},
			{Method: "POST", Path: "/api/v1/feature-flags", Permission: PermissionManageSystem},
			{Method: "PUT", Path: "/api/v1/feature-flags/:flag_key", Permission: PermissionManageSystem},
			{Method: "DELETE", Path: "/api/v1/feature-flags/:flag_key", Permission: PermissionManageSystem},
			{Method: "GET", Path: "/api/v1/me/feature-flags", Permission: PermissionEvaluateOwn},
			{Method: "GET", Path: "/api/v1/public/flags"},
		},
		Migrations: modular.SQLMigrations(),
		Health:     []modular.HealthContributor{{ID: "feature_flags.evaluate", Critical: false}},
	}
}
