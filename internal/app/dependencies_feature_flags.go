package app

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	auditapp "github.com/korwlik23/go-api-starter/internal/modules/audit/application"
	auditdomain "github.com/korwlik23/go-api-starter/internal/modules/audit/domain"
	flagsmodule "github.com/korwlik23/go-api-starter/internal/modules/feature_flags"
	flagsgorm "github.com/korwlik23/go-api-starter/internal/modules/feature_flags/adapters/gorm"
	flagsapp "github.com/korwlik23/go-api-starter/internal/modules/feature_flags/application"
	flagshttp "github.com/korwlik23/go-api-starter/internal/modules/feature_flags/transport/http"
)

type featureFlagsRuntime struct {
	handler       *flagshttp.Handler
	readGuard     gin.HandlerFunc
	manageGuard   gin.HandlerFunc
	evaluateGuard gin.HandlerFunc
}

// buildFeatureFlagsRuntime is called only when MODULES_ENABLED lists feature_flags.
func buildFeatureFlagsRuntime(authorization authorizationRuntime) (featureFlagsRuntime, error) {
	repository, err := flagsgorm.NewRepository(authorization.transactions)
	if err != nil {
		return featureFlagsRuntime{}, err
	}
	service, err := flagsapp.NewService(flagsapp.Dependencies{
		Repository: repository, Transactions: authorization.transactions,
		Auditor: featureFlagAuditor{appender: authorization.auditor}, Now: time.Now,
	})
	if err != nil {
		return featureFlagsRuntime{}, err
	}
	handler, err := flagshttp.NewHandler(service)
	if err != nil {
		return featureFlagsRuntime{}, err
	}
	readGuard, err := newPermissionGuard(authorization.accounts, authorization.evaluator, flagsmodule.PermissionReadSystem, nil)
	if err != nil {
		return featureFlagsRuntime{}, err
	}
	manageGuard, err := newPermissionGuard(authorization.accounts, authorization.evaluator, flagsmodule.PermissionManageSystem, nil)
	if err != nil {
		return featureFlagsRuntime{}, err
	}
	evaluateGuard, err := newPermissionGuard(authorization.accounts, authorization.evaluator, flagsmodule.PermissionEvaluateOwn, currentPrincipalResourceID)
	if err != nil {
		return featureFlagsRuntime{}, err
	}
	return featureFlagsRuntime{handler: handler, readGuard: readGuard, manageGuard: manageGuard, evaluateGuard: evaluateGuard}, nil
}

type featureFlagAuditor struct{ appender authorizationAuditAppender }

func (auditor featureFlagAuditor) RecordFlagEvent(ctx context.Context, event flagsapp.FlagAuditEvent) error {
	if auditor.appender == nil || event.ActorUserID == "" || event.Flag.Key == "" {
		return ErrInvalidAuthorizationAuditAdapter
	}
	_, err := auditor.appender.Execute(ctx, auditapp.AppendCommand{
		Scope:  auditdomain.ScopeSystem,
		Actor:  auditdomain.Actor{Type: auditdomain.ActorUser, ID: event.ActorUserID},
		Action: event.Action, RequestID: event.RequestID,
		Data: map[string]any{
			"key": event.Flag.Key, "version": event.Flag.Version, "enabled": event.Flag.Enabled,
			"rollout_percentage": event.Flag.RolloutPercentage, "public": event.Flag.Public,
		},
	})
	return err
}
