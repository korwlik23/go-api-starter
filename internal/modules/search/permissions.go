package search

import "github.com/korwlik23/go-api-starter/internal/modular"

const (
	PermissionIndexReadSystem   = "search.index.read.system"
	PermissionIndexManageSystem = "search.index.manage.system"
)

func Permissions() []modular.Permission {
	return []modular.Permission{
		{Key: PermissionIndexReadSystem, Scope: modular.ScopeSystem, Tier: modular.TierOptional},
		{Key: PermissionIndexManageSystem, Scope: modular.ScopeSystem, Tier: modular.TierOptional},
	}
}
