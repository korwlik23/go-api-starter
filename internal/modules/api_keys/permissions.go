package api_keys

import "github.com/korwlik23/go-api-starter/internal/modular"

const (
	PermissionReadOwn   = "api_keys.keys.read.own"
	PermissionManageOwn = "api_keys.keys.manage.own"
)

func Permissions() []modular.Permission {
	return []modular.Permission{
		{Key: PermissionReadOwn, Scope: modular.ScopeOwn, Tier: modular.TierOptional},
		{Key: PermissionManageOwn, Scope: modular.ScopeOwn, Tier: modular.TierOptional},
	}
}
