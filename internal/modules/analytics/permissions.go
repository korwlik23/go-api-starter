package analytics

import "github.com/korwlik23/go-api-starter/internal/modular"

const PermissionReportsReadSystem = "analytics.reports.read.system"

func Permissions() []modular.Permission {
	return []modular.Permission{
		{Key: PermissionReportsReadSystem, Scope: modular.ScopeSystem, Tier: modular.TierOptional},
	}
}
