package import_export

import "github.com/korwlik23/go-api-starter/internal/modular"

const (
	PermissionExportSystem = "import_export.bundles.export.system"
	PermissionImportSystem = "import_export.bundles.import.system"
)

func Permissions() []modular.Permission {
	return []modular.Permission{
		{Key: PermissionExportSystem, Scope: modular.ScopeSystem, Tier: modular.TierOptional},
		{Key: PermissionImportSystem, Scope: modular.ScopeSystem, Tier: modular.TierOptional},
	}
}
