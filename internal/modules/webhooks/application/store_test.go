package application

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

var testNow = time.Unix(1_700_000_000, 0).UTC()

type memoryEndpoints struct {
	mutex sync.Mutex
	items []domain.Endpoint
}

func (store *memoryEndpoints) index(id string) int {
	return slices.IndexFunc(store.items, func(item domain.Endpoint) bool { return item.ID == id })
}

func (store *memoryEndpoints) List(context.Context) ([]domain.Endpoint, error) {
	return slices.Clone(store.items), nil
}

func (store *memoryEndpoints) Find(_ context.Context, id string) (domain.Endpoint, error) {
	if index := store.index(id); index >= 0 {
		return store.items[index], nil
	}
	return domain.Endpoint{}, ports.ErrNotFound
}

func (store *memoryEndpoints) Create(_ context.Context, endpoint domain.Endpoint) error {
	store.items = append(store.items, endpoint)
	return nil
}

func (store *memoryEndpoints) Update(_ context.Context, endpoint domain.Endpoint, expected int64) error {
	index := store.index(endpoint.ID)
	if index < 0 || store.items[index].Version != expected {
		return domain.ErrVersionConflict
	}
	store.items[index] = endpoint
	return nil
}

func (store *memoryEndpoints) Delete(_ context.Context, id string) error {
	index := store.index(id)
	if index < 0 {
		return ports.ErrNotFound
	}
	store.items = slices.Delete(store.items, index, index+1)
	return nil
}

func (store *memoryEndpoints) RecordSuccess(_ context.Context, id string) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.items[store.index(id)].ConsecutiveFailures = 0
	return nil
}

func (store *memoryEndpoints) RecordGivenUp(_ context.Context, id string, limit int, at time.Time) (bool, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	item := &store.items[store.index(id)]
	item.ConsecutiveFailures++
	if !item.Enabled || item.ConsecutiveFailures < limit {
		return false, nil
	}
	item.Enabled, item.AutoDisabledAt = false, &at
	return true, nil
}

type memoryDeliveries struct {
	mutex     sync.Mutex
	items     []domain.Delivery
	finishErr map[string]error
	purged    time.Time
}

func (store *memoryDeliveries) Enqueue(_ context.Context, deliveries []domain.Delivery) error {
	for _, delivery := range deliveries {
		if !slices.ContainsFunc(store.items, func(item domain.Delivery) bool {
			return item.EndpointID == delivery.EndpointID && item.EventID == delivery.EventID
		}) {
			store.items = append(store.items, delivery)
		}
	}
	return nil
}

func (store *memoryDeliveries) ListRecent(_ context.Context, _ string, limit int) ([]domain.Delivery, error) {
	return store.items[:min(limit, len(store.items))], nil
}

func (store *memoryDeliveries) ClaimDue(_ context.Context, now, _ time.Time, limit int) ([]domain.Delivery, error) {
	var claimed []domain.Delivery
	for index := range store.items {
		item := &store.items[index]
		if item.State == domain.DeliveryPending && !item.NextAttemptAt.After(now) && len(claimed) < limit {
			item.Attempts++
			claimed = append(claimed, *item)
		}
	}
	return claimed, nil
}

func (store *memoryDeliveries) Finish(_ context.Context, delivery domain.Delivery) (bool, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if err := store.finishErr[delivery.ID]; err != nil {
		return false, err
	}
	for index := range store.items {
		if store.items[index].ID == delivery.ID {
			store.items[index] = delivery
			return true, nil
		}
	}
	return false, nil
}

func (store *memoryDeliveries) DeleteCreatedBefore(_ context.Context, before time.Time) error {
	store.purged = before
	return nil
}

type plainTransactions struct{}

func (plainTransactions) WithinTransaction(ctx context.Context, work func(context.Context) error) error {
	return work(ctx)
}

type recordedAudit struct {
	mutex  sync.Mutex
	events []AuditEvent
	err    error
}

func (audit *recordedAudit) RecordWebhookEvent(_ context.Context, event AuditEvent) error {
	audit.mutex.Lock()
	defer audit.mutex.Unlock()
	audit.events = append(audit.events, event)
	return audit.err
}

func (audit *recordedAudit) actions() []string {
	actions := []string{}
	for _, event := range audit.events {
		actions = append(actions, event.Action)
	}
	return actions
}

// reversibleSecrets stands in for encryption and keeps the endpoint binding.
type reversibleSecrets struct{}

func (reversibleSecrets) Seal(id, secret string) (domain.SealedSecret, error) {
	return domain.SealedSecret{KeyVersion: 1, Nonce: []byte(id), Ciphertext: []byte(secret)}, nil
}

func (reversibleSecrets) Open(id string, sealed domain.SealedSecret) (string, error) {
	if string(sealed.Nonce) != id {
		return "", errors.New("wrong endpoint")
	}
	return string(sealed.Ciphertext), nil
}

func sequentialIDs() func() (string, error) {
	next := 0
	return func() (string, error) {
		next++
		return "id-" + strconv.Itoa(next), nil
	}
}

func storedEndpoint(t *testing.T, id string, change ...func(*domain.Values)) domain.Endpoint {
	t.Helper()
	values := domain.Values{URL: "https://" + id + ".example.com", Events: []string{events.ContentPublished}, Enabled: true}
	for _, apply := range change {
		apply(&values)
	}
	endpoint, err := domain.NewEndpoint(id, values, testNow)
	require.NoError(t, err)
	secret, err := domain.NewSecret(make([]byte, domain.SecretBytes))
	require.NoError(t, err)
	endpoint.Secret, err = reversibleSecrets{}.Seal(id, secret)
	require.NoError(t, err)
	return endpoint
}
