package app

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	auditapp "github.com/korwlik23/go-api-starter/internal/modules/audit/application"
	auditdomain "github.com/korwlik23/go-api-starter/internal/modules/audit/domain"
	authorizationdomain "github.com/korwlik23/go-api-starter/internal/modules/authorization/domain"
	redirectsapp "github.com/korwlik23/go-api-starter/internal/modules/discoverability/application/redirects"
	seoapp "github.com/korwlik23/go-api-starter/internal/modules/discoverability/application/settings"
	importexportmodule "github.com/korwlik23/go-api-starter/internal/modules/import_export"
	transfergorm "github.com/korwlik23/go-api-starter/internal/modules/import_export/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/adapters/sections"
	transferapp "github.com/korwlik23/go-api-starter/internal/modules/import_export/application"
	transferdomain "github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	transferports "github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
	transferhttp "github.com/korwlik23/go-api-starter/internal/modules/import_export/transport/http"
	mediagorm "github.com/korwlik23/go-api-starter/internal/modules/media/adapters/gorm"
	menusapp "github.com/korwlik23/go-api-starter/internal/modules/navigation/application/menus"
	publishinggorm "github.com/korwlik23/go-api-starter/internal/modules/publishing/adapters/gorm"
	contentapp "github.com/korwlik23/go-api-starter/internal/modules/publishing/application/content"
	settingsapp "github.com/korwlik23/go-api-starter/internal/modules/settings/application"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/jobs"
)

// transferableCMS is what a transfer uses of the CMS modules.
type transferableCMS struct {
	content   *publishinggorm.ContentRepository
	mutations *contentapp.ContentMutations
	menus     *menusapp.Service
	redirects *redirectsapp.Service
	seo       *seoapp.Service
}

type importExportRuntime struct {
	handler     *transferhttp.Handler
	exportGuard gin.HandlerFunc
	importGuard gin.HandlerFunc
	job         jobs.Job
}

// buildImportExportRuntime is called only when MODULES_ENABLED lists import_export.
func buildImportExportRuntime(
	cfg config.Config, authorization authorizationRuntime, cms transferableCMS, settings *settingsapp.Service, locales sections.LocaleReader,
) (importExportRuntime, error) {
	fail := func(err error) (importExportRuntime, error) { return importExportRuntime{}, err }
	transfers, err := transfergorm.NewTransfers(authorization.transactions)
	if err != nil {
		return fail(err)
	}
	assets, err := mediagorm.NewTransactionalAssetRepository(authorization.transactions, cfg.Database.Driver)
	if err != nil {
		return fail(err)
	}
	source := sections.Source{Connections: authorization.transactions, Locales: locales}
	terms := sections.Taxonomies{Source: source, NewID: newRuntimeID, Now: time.Now}
	service, err := transferapp.NewService(transferapp.Dependencies{
		Sections: []transferports.Section{
			terms,
			sections.Content{Source: source, Repository: cms.content, Mutations: cms.mutations, Terms: terms},
			sections.Menus{Source: source, Service: cms.menus},
			sections.Redirects{Source: source, Service: cms.redirects},
			sections.SEODefaults{Source: source, Service: cms.seo},
			sections.Settings{Service: settings},
			sections.Media{Source: source, Assets: assets},
		},
		Transfers: transfers, Transactions: authorization.transactions,
		Authorizer: transferAuthorizer{workflowPermissionAuthorizer{evaluator: authorization.evaluator}},
		Auditor:    transferAuditor{appender: authorization.auditor}, NewID: newRuntimeID, Now: time.Now,
	})
	if err != nil {
		return fail(err)
	}
	runtime := importExportRuntime{job: service}
	if runtime.handler, err = transferhttp.NewHandler(service, authorization.accounts); err != nil {
		return fail(err)
	}
	if runtime.exportGuard, err = newPermissionGuard(authorization.accounts, authorization.evaluator, importexportmodule.PermissionExportSystem, nil); err != nil {
		return fail(err)
	}
	if runtime.importGuard, err = newPermissionGuard(authorization.accounts, authorization.evaluator, importexportmodule.PermissionImportSystem, nil); err != nil {
		return fail(err)
	}
	return runtime, nil
}

type transferAuthorizer struct {
	permissions workflowPermissionAuthorizer
}

func (authorizer transferAuthorizer) Allowed(ctx context.Context, actor transferdomain.Actor, permission string) (bool, error) {
	key, err := authorizationdomain.ParsePermissionKey(permission)
	if err != nil {
		return false, err
	}
	return authorizer.permissions.Allowed(ctx, actor.UserID, actor.AccountID, key, "")
}

type transferAuditor struct{ appender authorizationAuditAppender }

func (auditor transferAuditor) RecordTransfer(ctx context.Context, action string, transfer transferdomain.Transfer) error {
	if auditor.appender == nil || transfer.Actor.UserID == "" {
		return ErrInvalidAuthorizationAuditAdapter
	}
	_, err := auditor.appender.Execute(ctx, auditapp.AppendCommand{
		Scope: auditdomain.ScopeSystem, Actor: auditdomain.Actor{Type: auditdomain.ActorUser, ID: transfer.Actor.UserID},
		Action: action, RequestID: transfer.Actor.RequestID,
		Data: map[string]any{
			"transfer_id": transfer.ID, "checksum": transfer.Checksum, "overwrite": transfer.Overwrite, "entries": len(transfer.Report),
		},
	})
	return err
}
