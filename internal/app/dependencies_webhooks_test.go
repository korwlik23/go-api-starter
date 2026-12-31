package app

import (
	"context"
	"testing"

	webhooksapp "github.com/korwlik23/go-api-starter/internal/modules/webhooks/application"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/stretchr/testify/require"
)

func TestWebhookAuditEventsPassTheAuditRules(t *testing.T) {
	appender := &validatingAppender{}
	auditor := webhookAuditor{appender: appender}
	endpoint := domain.Endpoint{
		ID:      "018f1f64-7b2a-7c10-8bf2-3c40d5f67587",
		Values:  domain.Values{URL: "https://hooks.example.com/in?token=private", Events: []string{"content.published"}, Enabled: true},
		Version: 2,
	}
	user := webhooksapp.Actor{UserID: "u", RequestID: "req-1"}
	for _, action := range []string{
		webhooksapp.AuditEndpointCreated, webhooksapp.AuditEndpointUpdated, webhooksapp.AuditEndpointDeleted, webhooksapp.AuditSecretRotated,
	} {
		require.NoError(t, auditor.RecordWebhookEvent(context.Background(), webhooksapp.AuditEvent{Action: action, Actor: user, Endpoint: endpoint}), action)
	}
	require.NoError(t, auditor.RecordWebhookEvent(context.Background(), webhooksapp.AuditEvent{Action: webhooksapp.AuditEndpointDisabled, Endpoint: endpoint}))
	require.Len(t, appender.events, 5)
	require.Contains(t, string(appender.events[0].Data), `"host":"hooks.example.com"`)
	require.NotContains(t, string(appender.events[0].Data), "private", "a url can carry a token")
	require.Error(t, auditor.RecordWebhookEvent(context.Background(), webhooksapp.AuditEvent{Action: webhooksapp.AuditEndpointCreated}))
}
