package app

import (
	"context"
	"crypto/rand"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
	auditapp "github.com/korwlik23/go-api-starter/internal/modules/audit/application"
	auditdomain "github.com/korwlik23/go-api-starter/internal/modules/audit/domain"
	webhooksmodule "github.com/korwlik23/go-api-starter/internal/modules/webhooks"
	webhookscrypto "github.com/korwlik23/go-api-starter/internal/modules/webhooks/adapters/crypto"
	webhooksgorm "github.com/korwlik23/go-api-starter/internal/modules/webhooks/adapters/gorm"
	webhookssender "github.com/korwlik23/go-api-starter/internal/modules/webhooks/adapters/http"
	webhooksapp "github.com/korwlik23/go-api-starter/internal/modules/webhooks/application"
	webhookshttp "github.com/korwlik23/go-api-starter/internal/modules/webhooks/transport/http"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/korwlik23/go-api-starter/internal/platform/jobs"
)

type webhooksRuntime struct {
	endpoints   *webhookshttp.EndpointHandler
	deliveries  *webhookshttp.DeliveryHandler
	readGuard   gin.HandlerFunc
	manageGuard gin.HandlerFunc
	testLimit   gin.HandlerFunc
	subscriber  events.Subscriber
	job         jobs.Job
}

// buildWebhooksRuntime is called only when MODULES_ENABLED lists webhooks.
func buildWebhooksRuntime(cfg config.Config, authorization authorizationRuntime, testLimit gin.HandlerFunc) (webhooksRuntime, error) {
	fail := func(err error) (webhooksRuntime, error) { return webhooksRuntime{}, err }
	keyring, err := config.ParseWebhookKeyring(cfg.Webhooks.ActiveKeyVersion, cfg.Webhooks.EncryptionKeys)
	if err != nil {
		return fail(err)
	}
	cipher, err := platformcrypto.NewEnvelopeCipher(keyring)
	if err != nil {
		return fail(err)
	}
	secrets, err := webhookscrypto.NewSecretBox(cipher)
	if err != nil {
		return fail(err)
	}
	endpoints, err := webhooksgorm.NewEndpointRepository(authorization.transactions)
	if err != nil {
		return fail(err)
	}
	deliveries, err := webhooksgorm.NewDeliveryRepository(authorization.transactions)
	if err != nil {
		return fail(err)
	}
	client, err := webhookssender.NewClient()
	if err != nil {
		return fail(err)
	}
	sender, err := webhookssender.NewSender(client)
	if err != nil {
		return fail(err)
	}
	auditor := webhookAuditor{appender: authorization.auditor}
	manage, err := webhooksapp.NewManageEndpoints(webhooksapp.ManageEndpointsDependencies{
		Endpoints: endpoints, Transactions: authorization.transactions, Auditor: auditor, Secrets: secrets,
		NewID: newRuntimeID, Random: rand.Reader, Now: time.Now,
		AllowHTTP: cfg.App.Environment == "development" || cfg.App.Environment == "test",
	})
	if err != nil {
		return fail(err)
	}
	queue, err := webhooksapp.NewQueueEvent(endpoints, deliveries, newRuntimeID, time.Now)
	if err != nil {
		return fail(err)
	}
	queueTest, err := webhooksapp.NewQueueTestEvent(endpoints, deliveries, newRuntimeID, time.Now)
	if err != nil {
		return fail(err)
	}
	list, err := webhooksapp.NewListDeliveries(endpoints, deliveries)
	if err != nil {
		return fail(err)
	}
	deliver, err := webhooksapp.NewDeliver(webhooksapp.DeliverDependencies{
		Endpoints: endpoints, Deliveries: deliveries, Transactions: authorization.transactions,
		Auditor: auditor, Secrets: secrets, Sender: sender, Now: time.Now,
	})
	if err != nil {
		return fail(err)
	}
	endpointHandler, err := webhookshttp.NewEndpointHandler(manage)
	if err != nil {
		return fail(err)
	}
	deliveryHandler, err := webhookshttp.NewDeliveryHandler(list, queueTest)
	if err != nil {
		return fail(err)
	}
	readGuard, err := newPermissionGuard(authorization.accounts, authorization.evaluator, webhooksmodule.PermissionReadSystem, nil)
	if err != nil {
		return fail(err)
	}
	manageGuard, err := newPermissionGuard(authorization.accounts, authorization.evaluator, webhooksmodule.PermissionManageSystem, nil)
	if err != nil {
		return fail(err)
	}
	return webhooksRuntime{
		endpoints: endpointHandler, deliveries: deliveryHandler, readGuard: readGuard, manageGuard: manageGuard,
		testLimit: testLimit, subscriber: queue, job: deliver,
	}, nil
}

type webhookAuditor struct{ appender authorizationAuditAppender }

// RecordWebhookEvent names the receiver by host only: a full URL can carry a token.
func (auditor webhookAuditor) RecordWebhookEvent(ctx context.Context, event webhooksapp.AuditEvent) error {
	actor := auditdomain.Actor{Type: auditdomain.ActorUser, ID: event.Actor.UserID}
	if event.Action == webhooksapp.AuditEndpointDisabled {
		actor = auditdomain.Actor{Type: auditdomain.ActorSystem}
	}
	if auditor.appender == nil || event.Endpoint.ID == "" || (actor.Type == auditdomain.ActorUser && actor.ID == "") {
		return ErrInvalidAuthorizationAuditAdapter
	}
	target, err := url.Parse(event.Endpoint.URL)
	if err != nil {
		return ErrInvalidAuthorizationAuditAdapter
	}
	eventTypes := make([]any, 0, len(event.Endpoint.Events))
	for _, eventType := range event.Endpoint.Events {
		eventTypes = append(eventTypes, eventType)
	}
	_, err = auditor.appender.Execute(ctx, auditapp.AppendCommand{
		Scope: auditdomain.ScopeSystem, Actor: actor, Action: event.Action, RequestID: event.Actor.RequestID,
		Data: map[string]any{
			"webhook_id": event.Endpoint.ID, "host": target.Hostname(), "enabled": event.Endpoint.Enabled,
			"event_types": eventTypes, "version": event.Endpoint.Version,
		},
	})
	return err
}
