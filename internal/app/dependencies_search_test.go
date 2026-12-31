package app

import (
	"context"
	"testing"

	searchapp "github.com/korwlik23/go-api-starter/internal/modules/search/application"
	"github.com/stretchr/testify/require"
)

func TestSearchAuditEventsPassTheAuditRules(t *testing.T) {
	appender := &validatingAppender{}
	auditor := searchAuditor{appender: appender}
	event := searchapp.AuditEvent{Action: searchapp.AuditIndexRebuild, Actor: searchapp.Actor{UserID: "u", RequestID: "req-1"}}
	require.NoError(t, auditor.RecordSearchEvent(context.Background(), event))
	require.Len(t, appender.events, 1)
	event.Actor.UserID = ""
	require.Error(t, auditor.RecordSearchEvent(context.Background(), event))
}
