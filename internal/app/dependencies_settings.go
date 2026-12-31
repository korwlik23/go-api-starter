package app

import (
	"github.com/gin-gonic/gin"
	settingsmodule "github.com/korwlik23/go-api-starter/internal/modules/settings"
	settingsgorm "github.com/korwlik23/go-api-starter/internal/modules/settings/adapters/gorm"
	settingsapp "github.com/korwlik23/go-api-starter/internal/modules/settings/application"
	settingshttp "github.com/korwlik23/go-api-starter/internal/modules/settings/transport/http"
)

type settingsRuntime struct {
	service       *settingsapp.Service
	handler       *settingshttp.Handler
	publicHandler *settingshttp.PublicSiteSettingsHandler
	readGuard     gin.HandlerFunc
	manageGuard   gin.HandlerFunc
}

func buildSettingsRuntime(authorization authorizationRuntime) (settingsRuntime, error) {
	repository, err := settingsgorm.NewRepositoryWithDependencies(authorization.transactions)
	if err != nil {
		return settingsRuntime{}, err
	}
	service, err := settingsapp.NewService(authorization.systemAuthorizer, repository, authorization.transactions, authorizationAuditAdapter{appender: authorization.auditor})
	if err != nil {
		return settingsRuntime{}, err
	}
	handler, err := settingshttp.NewHandler(service)
	if err != nil {
		return settingsRuntime{}, err
	}
	publicQuery, err := settingsapp.NewPublicSiteSettingsQuery(repository)
	if err != nil {
		return settingsRuntime{}, err
	}
	publicHandler, err := settingshttp.NewPublicSiteSettingsHandler(publicQuery)
	if err != nil {
		return settingsRuntime{}, err
	}
	readGuard, err := newPermissionGuard(authorization.accounts, authorization.evaluator, settingsmodule.PermissionReadSystem, nil)
	if err != nil {
		return settingsRuntime{}, err
	}
	manageGuard, err := newPermissionGuard(authorization.accounts, authorization.evaluator, settingsmodule.PermissionManageSystem, nil)
	if err != nil {
		return settingsRuntime{}, err
	}
	return settingsRuntime{service: service, handler: handler, publicHandler: publicHandler, readGuard: readGuard, manageGuard: manageGuard}, nil
}
