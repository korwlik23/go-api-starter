package feature_flags

import "github.com/korwlik23/go-api-starter/internal/modular"

const (
	PermissionReadSystem   = "feature_flags.flags.read.system"
	PermissionManageSystem = "feature_flags.flags.manage.system"
	PermissionEvaluateOwn  = "feature_flags.flags.evaluate.own"
)

func Permissions() []modular.Permission {
	return []modular.Permission{
		{Key: PermissionReadSystem, Scope: modular.ScopeSystem, Tier: modular.TierOptional},
		{Key: PermissionManageSystem, Scope: modular.ScopeSystem, Tier: modular.TierOptional},
		{Key: PermissionEvaluateOwn, Scope: modular.ScopeOwn, Tier: modular.TierOptional},
	}
}
