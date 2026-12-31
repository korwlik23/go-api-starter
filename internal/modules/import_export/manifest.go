// Package import_export is the optional module that moves content and settings
// between installations as one JSON file. It is off unless MODULES_ENABLED
// lists import_export.
package import_export

import "github.com/korwlik23/go-api-starter/internal/modular"

func Manifest() modular.Manifest {
	return modular.Manifest{
		ID: "import_export", Tier: modular.TierOptional, Disableable: true,
		Dependencies: []string{
			"authorization", "audit", "discoverability", "localization", "media", "navigation", "publishing", "settings",
		},
		RequiredCapabilities: []string{"authorization.evaluate", "audit.append", "database.sql"},
		ProvidedCapabilities: []string{"import_export.transfer"},
		Permissions:          Permissions(),
		Routes: []modular.Route{
			{Method: "GET", Path: "/api/v1/import-export/exports", Permission: PermissionExportSystem},
			{Method: "POST", Path: "/api/v1/import-export/exports", Permission: PermissionExportSystem},
			{Method: "GET", Path: "/api/v1/import-export/exports/:transfer_id/bundle", Permission: PermissionExportSystem},
			{Method: "GET", Path: "/api/v1/import-export/imports", Permission: PermissionImportSystem},
			{Method: "POST", Path: "/api/v1/import-export/imports", Permission: PermissionImportSystem},
			{Method: "GET", Path: "/api/v1/import-export/imports/:transfer_id", Permission: PermissionImportSystem},
			{Method: "POST", Path: "/api/v1/import-export/imports/:transfer_id/confirm", Permission: PermissionImportSystem},
		},
		Migrations: modular.SQLMigrations(),
		Health:     []modular.HealthContributor{{ID: "import_export.transfer", Critical: false}},
	}
}
