package application

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
)

const (
	deliveriesPerRun = 50
	// senders lets healthy endpoints go on while a dead one waits for its timeout.
	senders = 10
	// SendTimeout bounds one attempt.
	SendTimeout  = 10 * time.Second
	storeTimeout = 10 * time.Second
	// A run needs at most deliveriesPerRun/senders rounds, so the lease outlives it.
	deliveryLease = (deliveriesPerRun/senders)*(SendTimeout+storeTimeout) + 20*time.Second
	// DeliveryRetention is how long the delivery log is kept.
	DeliveryRetention = 30 * 24 * time.Hour
)

// Message is one signed attempt.
type Message struct {
	URL       string
	ID        string
	At        time.Time
	Signature string
	Payload   []byte
}

// Sender posts a message. A failed attempt is an outcome, not an error.
type Sender interface {
	Send(context.Context, Message) domain.Outcome
}

type DeliverDependencies struct {
	Endpoints    ports.EndpointRepository
	Deliveries   ports.DeliveryRepository
	Transactions database.Transactor
	Auditor      Auditor
	Secrets      Secrets
	Sender       Sender
	Now          func() time.Time
}

// Deliver sends due deliveries, at least once each. Several API instances may
// run it at the same time.
type Deliver struct{ dependencies DeliverDependencies }

func NewDeliver(dependencies DeliverDependencies) (*Deliver, error) {
	if dependencies.Endpoints == nil || dependencies.Deliveries == nil || dependencies.Transactions == nil ||
		dependencies.Auditor == nil || dependencies.Secrets == nil || dependencies.Sender == nil || dependencies.Now == nil {
		return nil, ErrInvalidDependencies
	}
	return &Deliver{dependencies: dependencies}, nil
}

func (*Deliver) ID() string { return "webhooks.deliver" }

func (deliver *Deliver) Run(ctx context.Context) error {
	if ctx.Err() != nil {
		return nil
	}
	now := deliver.dependencies.Now().UTC()
	claimed, err := deliver.dependencies.Deliveries.ClaimDue(ctx, now, now.Add(deliveryLease), deliveriesPerRun)
	if err != nil {
		return err
	}
	if len(claimed) > 0 {
		err = deliver.sendAll(ctx, claimed)
	}
	return errors.Join(err, deliver.dependencies.Deliveries.DeleteCreatedBefore(ctx, now.Add(-DeliveryRetention)))
}

func (deliver *Deliver) sendAll(ctx context.Context, claimed []domain.Delivery) error {
	list, err := deliver.dependencies.Endpoints.List(ctx)
	if err != nil {
		return err
	}
	endpoints := make(map[string]domain.Endpoint, len(list))
	for _, endpoint := range list {
		endpoints[endpoint.ID] = endpoint
	}
	failures := make([]error, len(claimed))
	slots := make(chan struct{}, senders)
	var running sync.WaitGroup
	for index, delivery := range claimed {
		endpoint, exists := endpoints[delivery.EndpointID]
		if !exists {
			continue
		}
		slots <- struct{}{}
		// What was claimed but not started is due again when its lease ends.
		if ctx.Err() != nil {
			break
		}
		running.Go(func() {
			defer func() { <-slots }()
			failures[index] = deliver.attempt(ctx, endpoint, delivery)
		})
	}
	running.Wait()
	return errors.Join(failures...)
}

// attempt sends one delivery and stores the result, also when shutdown starts
// meanwhile.
func (deliver *Deliver) attempt(ctx context.Context, endpoint domain.Endpoint, delivery domain.Delivery) (err error) {
	defer func() {
		if recover() != nil {
			err = fmt.Errorf("webhooks: delivery %s panicked", delivery.ID)
		}
	}()
	finishing := context.WithoutCancel(ctx)
	sending, cancelSending := context.WithTimeout(finishing, SendTimeout)
	defer cancelSending()
	outcome := deliver.send(sending, endpoint, delivery)
	storing, cancelStoring := context.WithTimeout(finishing, storeTimeout)
	defer cancelStoring()
	if err := deliver.store(storing, endpoint, delivery.After(outcome)); err != nil {
		return fmt.Errorf("store webhook delivery %s: %w", delivery.ID, err)
	}
	return nil
}

func (deliver *Deliver) send(ctx context.Context, endpoint domain.Endpoint, delivery domain.Delivery) domain.Outcome {
	started := deliver.dependencies.Now().UTC()
	secret, err := deliver.dependencies.Secrets.Open(endpoint.ID, endpoint.Secret)
	if err != nil {
		return domain.Outcome{Failure: domain.FailureSecret, At: started}
	}
	signature, err := domain.Sign(secret, delivery.EventID, started, delivery.Payload)
	if err != nil {
		return domain.Outcome{Failure: domain.FailureSecret, At: started}
	}
	outcome := deliver.dependencies.Sender.Send(ctx, Message{
		URL: endpoint.URL, ID: delivery.EventID, At: started, Signature: signature, Payload: delivery.Payload,
	})
	outcome.At = deliver.dependencies.Now().UTC()
	outcome.Latency = outcome.At.Sub(started)
	return outcome
}

func (deliver *Deliver) store(ctx context.Context, endpoint domain.Endpoint, delivery domain.Delivery) error {
	return deliver.dependencies.Transactions.WithinTransaction(ctx, func(ctx context.Context) error {
		current, err := deliver.dependencies.Deliveries.Finish(ctx, delivery)
		if err != nil || !current || delivery.IsTest() {
			return err
		}
		switch delivery.State {
		case domain.DeliverySucceeded:
			return deliver.dependencies.Endpoints.RecordSuccess(ctx, endpoint.ID)
		case domain.DeliveryFailed:
			disabled, err := deliver.dependencies.Endpoints.RecordGivenUp(
				ctx, endpoint.ID, domain.MaximumConsecutiveFailures, delivery.Last.At,
			)
			if err != nil || !disabled {
				return err
			}
			endpoint.Enabled = false
			return deliver.dependencies.Auditor.RecordWebhookEvent(ctx, AuditEvent{Action: AuditEndpointDisabled, Endpoint: endpoint})
		default:
			return nil
		}
	})
}
