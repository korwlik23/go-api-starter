// Package webhooks is the optional module that sends signed domain events to
// other systems. It is off unless MODULES_ENABLED lists webhooks.
package webhooks

import "github.com/korwlik23/go-api-starter/internal/modular"

func Manifest() modular.Manifest {
	return modular.Manifest{
		ID: "webhooks", Tier: modular.TierOptional, Disableable: true,
		Dependencies:         []string{"authorization", "audit", "operations"},
		RequiredCapabilities: []string{"authorization.evaluate", "audit.append", "database.sql"},
		ProvidedCapabilities: []string{"webhooks.deliver"},
		Permissions:          Permissions(),
		Routes: []modular.Route{
			{Method: "GET", Path: "/api/v1/webhooks", Permission: PermissionReadSystem},
			{Method: "POST", Path: "/api/v1/webhooks", Permission: PermissionManageSystem},
			{Method: "PUT", Path: "/api/v1/webhooks/:webhook_id", Permission: PermissionManageSystem},
			{Method: "DELETE", Path: "/api/v1/webhooks/:webhook_id", Permission: PermissionManageSystem},
			{Method: "POST", Path: "/api/v1/webhooks/:webhook_id/secret", Permission: PermissionManageSystem},
			{Method: "POST", Path: "/api/v1/webhooks/:webhook_id/test", Permission: PermissionManageSystem},
			{Method: "GET", Path: "/api/v1/webhooks/:webhook_id/deliveries", Permission: PermissionReadSystem},
		},
		Migrations: modular.SQLMigrations(),
		Health:     []modular.HealthContributor{{ID: "webhooks.deliver", Critical: false}},
	}
}
