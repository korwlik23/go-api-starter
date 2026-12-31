package application

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

type scriptedSender struct {
	mutex    sync.Mutex
	messages []Message
	outcome  domain.Outcome
}

func (sender *scriptedSender) Send(_ context.Context, message Message) domain.Outcome {
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	sender.messages = append(sender.messages, message)
	return sender.outcome
}

type deliverySetup struct {
	endpoints  *memoryEndpoints
	deliveries *memoryDeliveries
	audit      *recordedAudit
	sender     *scriptedSender
	job        *Deliver
}

func newDeliverySetup(t *testing.T, outcome domain.Outcome, deliveries ...domain.Delivery) deliverySetup {
	t.Helper()
	setup := deliverySetup{
		endpoints:  &memoryEndpoints{items: []domain.Endpoint{storedEndpoint(t, "one")}},
		deliveries: &memoryDeliveries{items: deliveries, finishErr: map[string]error{}},
		audit:      &recordedAudit{}, sender: &scriptedSender{outcome: outcome},
	}
	job, err := NewDeliver(DeliverDependencies{
		Endpoints: setup.endpoints, Deliveries: setup.deliveries, Transactions: plainTransactions{},
		Auditor: setup.audit, Secrets: reversibleSecrets{}, Sender: setup.sender,
		Now: func() time.Time { return testNow },
	})
	require.NoError(t, err)
	setup.job = job
	return setup
}

func dueDelivery(id string) domain.Delivery {
	return domain.Delivery{
		ID: id, EndpointID: "one", EventID: "event-" + id, EventType: events.ContentPublished,
		Payload: []byte(`{"id":"` + id + `"}`), State: domain.DeliveryPending, NextAttemptAt: testNow,
	}
}

func TestDeliverSendsASignedMessage(t *testing.T) {
	t.Parallel()

	setup := newDeliverySetup(t, domain.Outcome{StatusCode: 200, ResponseBody: "ok"}, dueDelivery("a"))
	setup.endpoints.items[0].ConsecutiveFailures = 3
	require.NoError(t, setup.job.Run(context.Background()))

	message := setup.sender.messages[0]
	secret, err := reversibleSecrets{}.Open("one", setup.endpoints.items[0].Secret)
	require.NoError(t, err)
	signature, err := domain.Sign(secret, "event-a", testNow, []byte(`{"id":"a"}`))
	require.NoError(t, err)
	require.Equal(t, Message{
		URL: "https://one.example.com", ID: "event-a", At: testNow, Signature: signature, Payload: []byte(`{"id":"a"}`),
	}, message)
	require.Equal(t, domain.DeliverySucceeded, setup.deliveries.items[0].State)
	require.Equal(t, "ok", setup.deliveries.items[0].Last.ResponseBody)
	require.Zero(t, setup.endpoints.items[0].ConsecutiveFailures)
	require.Equal(t, testNow.Add(-DeliveryRetention), setup.deliveries.purged)
}

func TestDeliverRetriesBeforeItCountsAFailure(t *testing.T) {
	t.Parallel()

	setup := newDeliverySetup(t, domain.Outcome{StatusCode: 503, Failure: domain.FailureStatus}, dueDelivery("a"))
	require.NoError(t, setup.job.Run(context.Background()))
	require.Equal(t, domain.DeliveryPending, setup.deliveries.items[0].State)
	require.Equal(t, testNow.Add(time.Minute), setup.deliveries.items[0].NextAttemptAt)
	require.Zero(t, setup.endpoints.items[0].ConsecutiveFailures)
}

func TestDeliverTurnsOffAnEndpointThatKeepsFailing(t *testing.T) {
	t.Parallel()

	last := dueDelivery("a")
	last.Attempts = domain.MaximumAttempts - 1
	setup := newDeliverySetup(t, domain.Outcome{Failure: domain.FailureTimeout}, last)
	setup.endpoints.items[0].ConsecutiveFailures = domain.MaximumConsecutiveFailures - 1
	require.NoError(t, setup.job.Run(context.Background()))
	require.Equal(t, domain.DeliveryFailed, setup.deliveries.items[0].State)
	require.False(t, setup.endpoints.items[0].Enabled)
	require.Equal(t, []string{AuditEndpointDisabled}, setup.audit.actions())
	require.Empty(t, setup.audit.events[0].Actor.UserID)
	require.Equal(t, "one", setup.audit.events[0].Endpoint.ID)
}

func TestATestDeliveryDoesNotCount(t *testing.T) {
	t.Parallel()

	test := dueDelivery("a")
	test.EventType = domain.TestEvent
	setup := newDeliverySetup(t, domain.Outcome{Failure: domain.FailureTimeout}, test)
	setup.endpoints.items[0].ConsecutiveFailures = domain.MaximumConsecutiveFailures - 1
	require.NoError(t, setup.job.Run(context.Background()))
	require.Equal(t, domain.DeliveryFailed, setup.deliveries.items[0].State)
	require.True(t, setup.endpoints.items[0].Enabled)

	setup.sender.outcome = domain.Outcome{StatusCode: 200}
	setup.deliveries.items = []domain.Delivery{test}
	require.NoError(t, setup.job.Run(context.Background()))
	require.Equal(t, domain.MaximumConsecutiveFailures-1, setup.endpoints.items[0].ConsecutiveFailures)
}

func TestOneBrokenDeliveryDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()

	setup := newDeliverySetup(t, domain.Outcome{StatusCode: 200}, dueDelivery("a"), dueDelivery("b"))
	broken := errors.New("database unavailable")
	setup.deliveries.finishErr["a"] = broken
	require.ErrorIs(t, setup.job.Run(context.Background()), broken)
	require.Equal(t, domain.DeliverySucceeded, setup.deliveries.items[1].State)
}

func TestAnUnreadableSecretFailsTheAttemptWithoutSending(t *testing.T) {
	t.Parallel()

	setup := newDeliverySetup(t, domain.Outcome{StatusCode: 200}, dueDelivery("a"))
	setup.endpoints.items[0].Secret.Nonce = []byte("other")
	require.NoError(t, setup.job.Run(context.Background()))
	require.Empty(t, setup.sender.messages)
	require.Equal(t, domain.FailureSecret, setup.deliveries.items[0].Last.Failure)
}

func TestDeliverStopsStartingWorkOnShutdown(t *testing.T) {
	t.Parallel()

	setup := newDeliverySetup(t, domain.Outcome{StatusCode: 200}, dueDelivery("a"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.NoError(t, setup.job.Run(ctx))
	require.Empty(t, setup.sender.messages)
}
