// Package analytics is the optional module that counts page views of visitors
// who agreed to it. It stores daily totals only: no address, browser, cookie or
// anything else about a person. It is off unless MODULES_ENABLED lists analytics.
package analytics

import "github.com/korwlik23/go-api-starter/internal/modular"

func Manifest() modular.Manifest {
	return modular.Manifest{
		ID: "analytics", Tier: modular.TierOptional, Disableable: true,
		Dependencies:         []string{"authorization", "localization", "operations"},
		RequiredCapabilities: []string{"authorization.evaluate", "database.sql"},
		ProvidedCapabilities: []string{"analytics.report"},
		Permissions:          Permissions(),
		Routes: []modular.Route{
			{Method: "GET", Path: "/api/v1/public/analytics"},
			{Method: "POST", Path: "/api/v1/public/analytics/views"},
			{Method: "GET", Path: "/api/v1/analytics/report", Permission: PermissionReportsReadSystem},
		},
		Migrations: modular.SQLMigrations(),
		Health:     []modular.HealthContributor{{ID: "analytics.views", Critical: false}},
	}
}
