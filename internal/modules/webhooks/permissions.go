package webhooks

import "github.com/korwlik23/go-api-starter/internal/modular"

const (
	PermissionReadSystem   = "webhooks.endpoints.read.system"
	PermissionManageSystem = "webhooks.endpoints.manage.system"
)

func Permissions() []modular.Permission {
	return []modular.Permission{
		{Key: PermissionReadSystem, Scope: modular.ScopeSystem, Tier: modular.TierOptional},
		{Key: PermissionManageSystem, Scope: modular.ScopeSystem, Tier: modular.TierOptional},
	}
}
