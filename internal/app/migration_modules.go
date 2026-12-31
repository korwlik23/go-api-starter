package app

import (
	accountsmodule "github.com/korwlik23/go-api-starter/internal/modules/accounts"
	analyticsmodule "github.com/korwlik23/go-api-starter/internal/modules/analytics"
	apikeysmodule "github.com/korwlik23/go-api-starter/internal/modules/api_keys"
	auditmodule "github.com/korwlik23/go-api-starter/internal/modules/audit"
	authorizationmodule "github.com/korwlik23/go-api-starter/internal/modules/authorization"
	discoverabilitymodule "github.com/korwlik23/go-api-starter/internal/modules/discoverability"
	featureflagsmodule "github.com/korwlik23/go-api-starter/internal/modules/feature_flags"
	identitymodule "github.com/korwlik23/go-api-starter/internal/modules/identity"
	importexportmodule "github.com/korwlik23/go-api-starter/internal/modules/import_export"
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
	"github.com/korwlik23/go-api-starter/internal/platform/database"
)

func MigrationModules() []database.MigrationModule {
	return []database.MigrationModule{
		identitymodule.MigrationModule(),
		accountsmodule.MigrationModule(),
		authorizationmodule.MigrationModule(),
		localizationmodule.MigrationModule(),
		operationsmodule.MigrationModule(),
		settingsmodule.MigrationModule(),
		notificationsmodule.MigrationModule(),
		auditmodule.MigrationModule(),
		publishingmodule.MigrationModule(),
		mediamodule.MigrationModule(),
		navigationmodule.MigrationModule(),
		discoverabilitymodule.MigrationModule(),
		apikeysmodule.MigrationModule(),
		featureflagsmodule.MigrationModule(),
		webhooksmodule.MigrationModule(),
		searchmodule.MigrationModule(),
		analyticsmodule.MigrationModule(),
		importexportmodule.MigrationModule(),
		oidcmodule.MigrationModule(),
	}
}
