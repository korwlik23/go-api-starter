package oidc

import "github.com/korwlik23/go-api-starter/internal/modular"

// Linking decides who can sign in as someone, so managing links is as powerful
// as changing the address of a user.
const (
	PermissionIdentitiesReadSystem   = "oidc.identities.read.system"
	PermissionIdentitiesManageSystem = "oidc.identities.manage.system"
)

func Permissions() []modular.Permission {
	return []modular.Permission{
		{Key: PermissionIdentitiesReadSystem, Scope: modular.ScopeSystem, Tier: modular.TierOptional},
		{Key: PermissionIdentitiesManageSystem, Scope: modular.ScopeSystem, Tier: modular.TierOptional},
	}
}
