package app

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	analyticsmodule "github.com/korwlik23/go-api-starter/internal/modules/analytics"
	analyticsgorm "github.com/korwlik23/go-api-starter/internal/modules/analytics/adapters/gorm"
	analyticsapp "github.com/korwlik23/go-api-starter/internal/modules/analytics/application"
	analyticshttp "github.com/korwlik23/go-api-starter/internal/modules/analytics/transport/http"
	localizationgorm "github.com/korwlik23/go-api-starter/internal/modules/localization/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/jobs"
	gormdb "gorm.io/gorm"
)

type analyticsRuntime struct {
	// public is nil without PUBLIC_ACCOUNT_ID, like the rest of the public content.
	public      *analyticshttp.PublicHandler
	report      *analyticshttp.ReportHandler
	publicLimit gin.HandlerFunc
	readGuard   gin.HandlerFunc
	job         jobs.Job
}

// buildAnalyticsRuntime is called only when MODULES_ENABLED lists analytics.
func buildAnalyticsRuntime(
	db *gormdb.DB, cfg config.Config, authorization authorizationRuntime, publicLimit gin.HandlerFunc,
) (analyticsRuntime, error) {
	fail := func(err error) (analyticsRuntime, error) { return analyticsRuntime{}, err }
	views, err := analyticsgorm.NewViews(authorization.transactions)
	if err != nil {
		return fail(err)
	}
	runtime := analyticsRuntime{publicLimit: publicLimit}
	account := strings.TrimSpace(cfg.Publishing.PublicAccountID)
	if account != "" {
		locales, err := localizationgorm.NewLocaleRepositoryWithDependencies(db, authorization.transactions, authorization.transactions)
		if err != nil {
			return fail(err)
		}
		record, err := analyticsapp.NewRecordView(views, time.Now)
		if err != nil {
			return fail(err)
		}
		if runtime.public, err = analyticshttp.NewPublicHandler(record, locales, account); err != nil {
			return fail(err)
		}
	}
	read, err := analyticsapp.NewReadReport(views, time.Now)
	if err != nil {
		return fail(err)
	}
	if runtime.report, err = analyticshttp.NewReportHandler(read, account); err != nil {
		return fail(err)
	}
	if runtime.job, err = analyticsapp.NewForgetOldViews(views, cfg.Analytics.RetentionDays, time.Now); err != nil {
		return fail(err)
	}
	if runtime.readGuard, err = newPermissionGuard(
		authorization.accounts, authorization.evaluator, analyticsmodule.PermissionReportsReadSystem, nil,
	); err != nil {
		return fail(err)
	}
	return runtime, nil
}
