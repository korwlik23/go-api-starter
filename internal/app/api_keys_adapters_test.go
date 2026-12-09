package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	apikeysapp "github.com/korwlik23/go-api-starter/internal/modules/api_keys/application"
	auditapp "github.com/korwlik23/go-api-starter/internal/modules/audit/application"
	auditdomain "github.com/korwlik23/go-api-starter/internal/modules/audit/domain"
	"github.com/stretchr/testify/require"
)

// validatingAppender runs the real audit event rules, which a fake auditor skips.
type validatingAppender struct{ events []auditdomain.Event }

func (appender *validatingAppender) Execute(_ context.Context, command auditapp.AppendCommand) (auditdomain.Event, error) {
	event, err := auditdomain.NewEvent(auditdomain.EventInput{
		ID: "event-id", Scope: command.Scope, AccountID: command.AccountID, Actor: command.Actor,
		Action: command.Action, OperationID: "operation-id", RequestID: command.RequestID,
		Data: command.Data, OccurredAt: time.Now(),
	})
	if err == nil {
		appender.events = append(appender.events, event)
	}
	return event, err
}

func TestAPIKeyAuditEventsPassTheAuditRules(t *testing.T) {
	scopes := make([]string, 64)
	for index := range scopes {
		scopes[index] = fmt.Sprintf("cms.resource%d.read.any", index)
	}
	appender := &validatingAppender{}
	auditor := apiKeyAuditor{appender: appender}

	for _, event := range []apikeysapp.KeyAuditEvent{
		{Action: apikeysapp.AuditKeyCreated, AccountID: "a", ActorUserID: "u", RequestID: "req-1", KeyID: "k", Prefix: "abcdefgh", Scopes: scopes},
		{Action: apikeysapp.AuditKeyRevoked, AccountID: "a", ActorUserID: "u", RequestID: "req-2", KeyID: "k", Prefix: "abcdefgh"},
	} {
		require.NoError(t, auditor.RecordKeyEvent(context.Background(), event), event.Action)
	}
	require.Len(t, appender.events, 2)
	require.Contains(t, string(appender.events[0].Data), `"scope_count":64`)
}
