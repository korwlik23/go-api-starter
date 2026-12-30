package app

import (
	"context"
	"testing"

	flagsapp "github.com/korwlik23/go-api-starter/internal/modules/feature_flags/application"
	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/domain"
	"github.com/stretchr/testify/require"
)

func TestFeatureFlagAuditEventsPassTheAuditRules(t *testing.T) {
	appender := &validatingAppender{}
	auditor := featureFlagAuditor{appender: appender}
	flag := domain.Flag{Key: "checkout.new-form", Enabled: true, RolloutPercentage: 25, Version: 2}
	for _, action := range []string{flagsapp.AuditFlagCreated, flagsapp.AuditFlagUpdated, flagsapp.AuditFlagDeleted} {
		require.NoError(t, auditor.RecordFlagEvent(context.Background(), flagsapp.FlagAuditEvent{
			Action: action, ActorUserID: "u", RequestID: "req-1", Flag: flag,
		}), action)
	}
	require.Len(t, appender.events, 3)
	require.Contains(t, string(appender.events[0].Data), `"rollout_percentage":25`)
	require.Error(t, auditor.RecordFlagEvent(context.Background(), flagsapp.FlagAuditEvent{Action: flagsapp.AuditFlagCreated}))
}
