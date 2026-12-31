// Package search is the optional module that finds content by its text. It is
// off unless MODULES_ENABLED lists search.
package search

import (
	"github.com/korwlik23/go-api-starter/internal/modular"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing"
)

func Manifest() modular.Manifest {
	return modular.Manifest{
		ID: "search", Tier: modular.TierOptional, Disableable: true,
		Dependencies:         []string{"authorization", "audit", "localization", "operations", "publishing"},
		RequiredCapabilities: []string{"authorization.evaluate", "audit.append", "database.sql"},
		ProvidedCapabilities: []string{"search.query"},
		Permissions:          Permissions(),
		Routes: []modular.Route{
			{Method: "GET", Path: "/api/v1/public/search/:locale"},
			// The search shows an editor what the content lists show, so it needs the
			// same permission.
			{Method: "GET", Path: "/api/v1/search/content", Permission: publishing.PermissionPagesReadOwn},
			{Method: "GET", Path: "/api/v1/search/index", Permission: PermissionIndexReadSystem},
			{Method: "POST", Path: "/api/v1/search/index/rebuild", Permission: PermissionIndexManageSystem},
		},
		Migrations: modular.SQLMigrations(),
		Health:     []modular.HealthContributor{{ID: "search.index", Critical: false}},
	}
}
