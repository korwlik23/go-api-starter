package app

import (
	"context"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	auditapp "github.com/korwlik23/go-api-starter/internal/modules/audit/application"
	auditdomain "github.com/korwlik23/go-api-starter/internal/modules/audit/domain"
	localizationgorm "github.com/korwlik23/go-api-starter/internal/modules/localization/adapters/gorm"
	searchmodule "github.com/korwlik23/go-api-starter/internal/modules/search"
	searchgorm "github.com/korwlik23/go-api-starter/internal/modules/search/adapters/gorm"
	searchapp "github.com/korwlik23/go-api-starter/internal/modules/search/application"
	searchhttp "github.com/korwlik23/go-api-starter/internal/modules/search/transport/http"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/korwlik23/go-api-starter/internal/platform/jobs"
	gormdb "gorm.io/gorm"
)

type searchRuntime struct {
	// public is nil without PUBLIC_ACCOUNT_ID, like the rest of the public content.
	public       *searchhttp.PublicHandler
	content      *searchhttp.ContentHandler
	index        *searchhttp.IndexHandler
	publicLimit  gin.HandlerFunc
	contentGuard gin.HandlerFunc
	readGuard    gin.HandlerFunc
	manageGuard  gin.HandlerFunc
	subscriber   events.Subscriber
	job          jobs.Job
}

// buildSearchRuntime is called only when MODULES_ENABLED lists search.
// contentGuard is the guard of the content lists.
func buildSearchRuntime(
	db *gormdb.DB, cfg config.Config, authorization authorizationRuntime, contentGuard, publicLimit gin.HandlerFunc,
) (searchRuntime, error) {
	fail := func(err error) (searchRuntime, error) { return searchRuntime{}, err }
	source, err := searchgorm.NewContentSource(authorization.transactions)
	if err != nil {
		return fail(err)
	}
	index, err := searchgorm.NewIndex(authorization.transactions)
	if err != nil {
		return fail(err)
	}
	locales, err := localizationgorm.NewLocaleRepositoryWithDependencies(db, authorization.transactions, authorization.transactions)
	if err != nil {
		return fail(err)
	}
	sync, err := searchapp.NewSyncContent(source, index, index, authorization.transactions, time.Now)
	if err != nil {
		return fail(err)
	}
	follow, err := searchapp.NewFollowEvents(sync)
	if err != nil {
		return fail(err)
	}
	catchUp, err := searchapp.NewCatchUp(sync, index, time.Now)
	if err != nil {
		return fail(err)
	}
	find, err := searchapp.NewFindContent(index)
	if err != nil {
		return fail(err)
	}
	manage, err := searchapp.NewManageIndex(index, authorization.transactions, searchAuditor{appender: authorization.auditor})
	if err != nil {
		return fail(err)
	}
	runtime := searchRuntime{contentGuard: contentGuard, publicLimit: publicLimit, subscriber: follow, job: catchUp}
	if account := strings.TrimSpace(cfg.Publishing.PublicAccountID); account != "" {
		if runtime.public, err = searchhttp.NewPublicHandler(find, locales, account); err != nil {
			return fail(err)
		}
	}
	if runtime.content, err = searchhttp.NewContentHandler(find, locales, authorization.accounts); err != nil {
		return fail(err)
	}
	if runtime.index, err = searchhttp.NewIndexHandler(manage); err != nil {
		return fail(err)
	}
	if runtime.readGuard, err = newPermissionGuard(authorization.accounts, authorization.evaluator, searchmodule.PermissionIndexReadSystem, nil); err != nil {
		return fail(err)
	}
	if runtime.manageGuard, err = newPermissionGuard(authorization.accounts, authorization.evaluator, searchmodule.PermissionIndexManageSystem, nil); err != nil {
		return fail(err)
	}
	return runtime, nil
}

type searchAuditor struct{ appender authorizationAuditAppender }

func (auditor searchAuditor) RecordSearchEvent(ctx context.Context, event searchapp.AuditEvent) error {
	if auditor.appender == nil || event.Actor.UserID == "" {
		return ErrInvalidAuthorizationAuditAdapter
	}
	_, err := auditor.appender.Execute(ctx, auditapp.AppendCommand{
		Scope: auditdomain.ScopeSystem, Actor: auditdomain.Actor{Type: auditdomain.ActorUser, ID: event.Actor.UserID},
		Action: event.Action, RequestID: event.Actor.RequestID, Data: map[string]any{},
	})
	return err
}
