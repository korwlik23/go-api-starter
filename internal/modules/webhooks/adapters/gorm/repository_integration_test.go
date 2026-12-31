package gorm_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/korwlik23/go-api-starter/internal/app"
	webhooksgorm "github.com/korwlik23/go-api-starter/internal/modules/webhooks/adapters/gorm"
	webhookshttp "github.com/korwlik23/go-api-starter/internal/modules/webhooks/adapters/http"
	webhooksapp "github.com/korwlik23/go-api-starter/internal/modules/webhooks/application"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/korwlik23/go-api-starter/internal/platform/outbound"
	"github.com/korwlik23/go-api-starter/tests/testsupport"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"
)

type repositories struct {
	endpoints  *webhooksgorm.EndpointRepository
	deliveries *webhooksgorm.DeliveryRepository
	db         *gormdb.DB
}

func openRepositories(t *testing.T) repositories {
	t.Helper()
	db := integrationDatabase(t)
	require.NoError(t, db.Exec("DELETE FROM webhook_endpoints").Error)
	endpoints, err := webhooksgorm.NewEndpointRepository(plainConnection{db: db})
	require.NoError(t, err)
	deliveries, err := webhooksgorm.NewDeliveryRepository(plainConnection{db: db})
	require.NoError(t, err)
	return repositories{endpoints: endpoints, deliveries: deliveries, db: db}
}

func (store repositories) endpoint(t *testing.T, target string) domain.Endpoint {
	t.Helper()
	endpoint, err := domain.NewEndpoint(uuid.NewString(), domain.Values{
		URL: target, Description: "ร้านค้า", Events: []string{events.ContentPublished}, Enabled: true,
	}, time.Now().UTC().Truncate(time.Second))
	require.NoError(t, err)
	endpoint.Secret = domain.SealedSecret{KeyVersion: 1, Nonce: bytes.Repeat([]byte{0xff}, 12), Ciphertext: []byte{0, 0xfe, 1}}
	require.NoError(t, store.endpoints.Create(context.Background(), endpoint))
	return endpoint
}

func delivery(endpoint domain.Endpoint, at time.Time) domain.Delivery {
	return domain.Delivery{
		ID: uuid.NewString(), EndpointID: endpoint.ID, EventID: uuid.NewString(), EventType: events.ContentPublished,
		Payload: []byte(`{"b": 1,  "a": "ก"}`), State: domain.DeliveryPending, NextAttemptAt: at, CreatedAt: at, UpdatedAt: at,
	}
}

func TestEndpointsAreStoredWithVersionsAndFailureCounts(t *testing.T) {
	store, ctx := openRepositories(t), context.Background()
	endpoint := store.endpoint(t, "https://hooks.example.com")
	found, err := store.endpoints.Find(ctx, endpoint.ID)
	require.NoError(t, err)
	require.Equal(t, endpoint, found)
	for _, missing := range []string{uuid.NewString(), "not-an-id"} {
		_, err = store.endpoints.Find(ctx, missing)
		require.ErrorIs(t, err, ports.ErrNotFound)
		require.ErrorIs(t, store.endpoints.Delete(ctx, missing), ports.ErrNotFound)
	}

	at := endpoint.CreatedAt.Add(time.Minute)
	for count := 1; count < 3; count++ {
		disabled, err := store.endpoints.RecordGivenUp(ctx, endpoint.ID, 3, at)
		require.NoError(t, err)
		require.False(t, disabled)
	}
	require.NoError(t, store.endpoints.RecordSuccess(ctx, endpoint.ID))
	disabledAt := []int{}
	for count := 1; count <= 4; count++ {
		disabled, err := store.endpoints.RecordGivenUp(ctx, endpoint.ID, 3, at)
		require.NoError(t, err)
		if disabled {
			disabledAt = append(disabledAt, count)
		}
	}
	require.Equal(t, []int{3}, disabledAt, "a success starts the count again, and turning off is reported once")
	listed, err := store.endpoints.List(ctx)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.False(t, listed[0].Enabled)
	require.Equal(t, &at, listed[0].AutoDisabledAt)

	on, err := listed[0].Update(endpoint.Values, listed[0].Version, at)
	require.NoError(t, err)
	require.ErrorIs(t, store.endpoints.Update(ctx, on, 1), domain.ErrVersionConflict)
	require.NoError(t, store.endpoints.Update(ctx, on, listed[0].Version))
	found, err = store.endpoints.Find(ctx, endpoint.ID)
	require.NoError(t, err)
	require.Equal(t, on, found, "zero and empty values must be saved")
}

func TestDeliveriesAreClaimedOnceAndKeptForAWhile(t *testing.T) {
	store, ctx := openRepositories(t), context.Background()
	endpoint := store.endpoint(t, "https://hooks.example.com")
	off := store.endpoint(t, "https://off.example.com")
	off.Enabled, off.Version = false, 2
	require.NoError(t, store.endpoints.Update(ctx, off, 1))
	now := time.Now().UTC().Truncate(time.Second)
	due, later, paused := delivery(endpoint, now), delivery(endpoint, now.Add(time.Minute)), delivery(off, now)
	require.NoError(t, store.deliveries.Enqueue(ctx, []domain.Delivery{due, later, paused}))
	repeat := due
	repeat.ID = uuid.NewString()
	require.NoError(t, store.deliveries.Enqueue(ctx, []domain.Delivery{repeat}), "an event arrives at least once")

	lease := now.Add(time.Minute / 2)
	claimed, err := store.deliveries.ClaimDue(ctx, now, lease, 10)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	require.Equal(t, due.ID, claimed[0].ID)
	require.Equal(t, due.Payload, claimed[0].Payload, "the stored bytes are what was signed")
	again, err := store.deliveries.ClaimDue(ctx, now, lease, 10)
	require.NoError(t, err)
	require.Empty(t, again)

	// The first sender stopped; the next one takes over after the lease.
	taken, err := store.deliveries.ClaimDue(ctx, lease, lease.Add(time.Minute), 10)
	require.NoError(t, err)
	require.Len(t, taken, 1)
	require.Equal(t, 2, taken[0].Attempts)
	outcome := domain.Outcome{StatusCode: 200, Latency: 15 * time.Millisecond, ResponseBody: "โอเค", At: lease}
	stored, err := store.deliveries.Finish(ctx, claimed[0].After(outcome))
	require.NoError(t, err)
	require.False(t, stored, "a late sender cannot overwrite the next attempt")
	stored, err = store.deliveries.Finish(ctx, taken[0].After(outcome))
	require.NoError(t, err)
	require.True(t, stored)

	log, err := store.deliveries.ListRecent(ctx, endpoint.ID, 10)
	require.NoError(t, err)
	require.Len(t, log, 2)
	require.Equal(t, later.ID, log[0].ID)
	require.Empty(t, log[0].Payload)
	require.Equal(t, domain.DeliverySucceeded, log[1].State)
	require.Equal(t, outcome, log[1].Last)

	require.NoError(t, store.deliveries.DeleteCreatedBefore(ctx, now.Add(time.Second)))
	log, err = store.deliveries.ListRecent(ctx, endpoint.ID, 10)
	require.NoError(t, err)
	require.Len(t, log, 1)
}

// plainClient stands in, because the outbound client refuses
// the loopback receiver of a test.
type plainClient struct{}

func (plainClient) Do(request *http.Request) (outbound.Response, error) {
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return outbound.Response{}, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	return outbound.Response{StatusCode: response.StatusCode, Body: body}, err
}

type fixedSecret string

func (fixedSecret) Seal(string, string) (domain.SealedSecret, error) {
	return domain.SealedSecret{}, nil
}
func (secret fixedSecret) Open(string, domain.SealedSecret) (string, error) {
	return string(secret), nil
}

type noAudit struct{}

func (noAudit) RecordWebhookEvent(context.Context, webhooksapp.AuditEvent) error { return nil }

func TestAReceiverCanVerifyAStoredDelivery(t *testing.T) {
	store, ctx := openRepositories(t), context.Background()
	secret, err := domain.NewSecret(bytes.Repeat([]byte{5}, domain.SecretBytes))
	require.NoError(t, err)
	verified := 0
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seconds, _ := strconv.ParseInt(r.Header.Get("webhook-timestamp"), 10, 64)
		signature, _ := domain.Sign(secret, r.Header.Get("webhook-id"), time.Unix(seconds, 0), body)
		if signature == r.Header.Get("webhook-signature") {
			verified++
		}
		_, _ = io.WriteString(w, "รับแล้ว")
	}))
	defer receiver.Close()
	endpoint := store.endpoint(t, receiver.URL)
	require.NoError(t, store.deliveries.Enqueue(ctx, []domain.Delivery{delivery(endpoint, time.Now().UTC().Add(-time.Second))}))
	sender, err := webhookshttp.NewSender(plainClient{})
	require.NoError(t, err)
	transactions, err := database.NewTransactionManager(store.db)
	require.NoError(t, err)
	job, err := webhooksapp.NewDeliver(webhooksapp.DeliverDependencies{
		Endpoints: store.endpoints, Deliveries: store.deliveries, Transactions: transactions,
		Auditor: noAudit{}, Secrets: fixedSecret(secret), Sender: sender, Now: time.Now,
	})
	require.NoError(t, err)
	require.NoError(t, job.Run(ctx))
	require.NoError(t, job.Run(ctx))
	require.Equal(t, 1, verified)
	log, err := store.deliveries.ListRecent(ctx, endpoint.ID, 10)
	require.NoError(t, err)
	require.Equal(t, domain.DeliverySucceeded, log[0].State)
	require.Equal(t, "รับแล้ว", log[0].Last.ResponseBody)
}

type plainConnection struct{ db *gormdb.DB }

func (connection plainConnection) Connection(ctx context.Context) (*gormdb.DB, error) {
	return connection.db.WithContext(ctx), nil
}

func integrationDatabase(t *testing.T) *gormdb.DB {
	t.Helper()

	if os.Getenv("RUN_DATABASE_INTEGRATION_TESTS") != "1" {
		t.Skip("database integration test is disabled")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	cfg := config.DatabaseConfig{
		Driver: requiredEnv(t, "DB_DRIVER"), Flavor: os.Getenv("DB_FLAVOR"),
		Host: requiredEnv(t, "DB_HOST"), Port: envInt(t, "DB_PORT"),
		Name: requiredEnv(t, "DB_NAME"), User: requiredEnv(t, "DB_USER"),
		Password: requiredEnv(t, "DB_PASSWORD"), TLSMode: requiredEnv(t, "DB_TLS_MODE"),
		TimeZone: requiredEnv(t, "DB_TIME_ZONE"), ConnectTimeout: envDuration(t, "DB_CONNECT_TIMEOUT"),
		MigrationLockTimeout:  envDuration(t, "DB_MIGRATION_LOCK_TIMEOUT"),
		MaxOpenConnections:    envInt(t, "DB_MAX_OPEN_CONNECTIONS"),
		MaxIdleConnections:    envInt(t, "DB_MAX_IDLE_CONNECTIONS"),
		ConnectionMaxLifetime: envDuration(t, "DB_CONNECTION_MAX_LIFETIME"),
	}
	require.NoError(t, testsupport.RequireDisposableDatabase(
		config.Config{App: config.AppConfig{Environment: config.Environment(os.Getenv("APP_ENV"))}, Database: cfg},
		os.Getenv("ALLOW_TEST_DATABASE_RESET"),
	))
	db, err := database.Open(ctx, cfg)
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	migrator, err := database.NewMigrator(sqlDB, cfg, app.MigrationModules())
	require.NoError(t, err)
	require.NoError(t, migrator.Up(ctx))
	return db
}

func requiredEnv(t *testing.T, key string) string {
	t.Helper()
	value := os.Getenv(key)
	require.NotEmpty(t, value, key)
	return value
}

func envInt(t *testing.T, key string) int {
	t.Helper()
	value, err := strconv.Atoi(requiredEnv(t, key))
	require.NoError(t, err, key)
	return value
}

func envDuration(t *testing.T, key string) time.Duration {
	t.Helper()
	value, err := time.ParseDuration(requiredEnv(t, key))
	require.NoError(t, err, key)
	return value
}
