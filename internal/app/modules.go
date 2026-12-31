package app

import (
	"fmt"

	"github.com/korwlik23/go-api-starter/internal/modular"
	accountsmodule "github.com/korwlik23/go-api-starter/internal/modules/accounts"
	analyticsmodule "github.com/korwlik23/go-api-starter/internal/modules/analytics"
	apikeysmodule "github.com/korwlik23/go-api-starter/internal/modules/api_keys"
	auditmodule "github.com/korwlik23/go-api-starter/internal/modules/audit"
	authorizationmodule "github.com/korwlik23/go-api-starter/internal/modules/authorization"
	discoverabilitymodule "github.com/korwlik23/go-api-starter/internal/modules/discoverability"
	featureflagsmodule "github.com/korwlik23/go-api-starter/internal/modules/feature_flags"
	identitymodule "github.com/korwlik23/go-api-starter/internal/modules/identity"
	importexportmodule "github.com/korwlik23/go-api-starter/internal/modules/import_export"
	jwtmodule "github.com/korwlik23/go-api-starter/internal/modules/jwt"
	localizationmodule "github.com/korwlik23/go-api-starter/internal/modules/localization"
	mediamodule "github.com/korwlik23/go-api-starter/internal/modules/media"
	navigationmodule "github.com/korwlik23/go-api-starter/internal/modules/navigation"
	notificationsmodule "github.com/korwlik23/go-api-starter/internal/modules/notifications"
	oidcmodule "github.com/korwlik23/go-api-starter/internal/modules/oidc"
	operationsmodule "github.com/korwlik23/go-api-starter/internal/modules/operations"
	publishingmodule "github.com/korwlik23/go-api-starter/internal/modules/publishing"
	searchmodule "github.com/korwlik23/go-api-starter/internal/modules/search"
	settingsmodule "github.com/korwlik23/go-api-starter/internal/modules/settings"
	webhooksmodule "github.com/korwlik23/go-api-starter/internal/modules/webhooks"
)

func Modules() (*modular.Registry, error) {
	return modular.NewRegistry([]modular.Manifest{
		identitymodule.Manifest(),
		accountsmodule.Manifest(),
		authorizationmodule.Manifest(),
		localizationmodule.Manifest(),
		auditmodule.Manifest(),
		operationsmodule.Manifest(),
		settingsmodule.Manifest(),
		notificationsmodule.Manifest(),
		publishingmodule.Manifest(),
		mediamodule.Manifest(),
		navigationmodule.Manifest(),
		discoverabilitymodule.Manifest(),
		apikeysmodule.Manifest(),
		featureflagsmodule.Manifest(),
		webhooksmodule.Manifest(),
		searchmodule.Manifest(),
		analyticsmodule.Manifest(),
		importexportmodule.Manifest(),
		oidcmodule.Manifest(),
		jwtmodule.Manifest(),
	})
}

// enabledModuleConfiguration turns MODULES_ENABLED into the full module state:
// core and default modules are always on, optional modules only when listed.
// Dependencies of a listed module must be listed too, so turning a module on
// never switches another one on silently.
func enabledModuleConfiguration(
	registry *modular.Registry,
	requested []string,
) (map[string]bool, error) {
	enabled := make(map[string]bool)
	if registry == nil {
		return enabled, nil
	}
	for _, manifest := range registry.Ordered() {
		enabled[manifest.ID] = manifest.Tier != modular.TierOptional
	}
	for _, id := range requested {
		manifest, exists := registry.Manifest(id)
		if !exists {
			return nil, fmt.Errorf("MODULES_ENABLED: unknown module %s", id)
		}
		if manifest.Tier != modular.TierOptional {
			return nil, fmt.Errorf("MODULES_ENABLED: module %s is not optional", id)
		}
		enabled[id] = true
	}
	for _, manifest := range registry.Ordered() {
		if !enabled[manifest.ID] {
			continue
		}
		for _, dependency := range manifest.Dependencies {
			if !enabled[dependency] {
				return nil, fmt.Errorf(
					"MODULES_ENABLED: module %s requires %s",
					manifest.ID,
					dependency,
				)
			}
		}
	}
	return enabled, nil
}
