package gorm_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/korwlik23/go-api-starter/internal/app"
	operationsgorm "github.com/korwlik23/go-api-starter/internal/modules/operations/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/modules/operations/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/korwlik23/go-api-starter/tests/testsupport"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestOutboxDeliversCommittedEventsOnceAtATime(t *testing.T) {
	ctx, db, transactions := openOutboxDatabase(t)
	outbox, err := operationsgorm.NewOutboxRepository(transactions)
	require.NoError(t, err)
	now := time.Now().UTC().Truncate(time.Microsecond)
	lease := now.Add(time.Minute)
	event := events.Event{
		ID: uuid.NewString(), Name: events.ContentPublished, AccountID: uuid.NewString(),
		SubjectID: uuid.NewString(), Data: map[string]string{"locale_id": uuid.NewString()}, OccurredAt: now,
	}

	rollback := errors.New("rollback")
	require.ErrorIs(t, transactions.WithinTransaction(ctx, func(tx context.Context) error {
		require.NoError(t, outbox.Append(tx, event))
		return rollback
	}), rollback)
	claimed, err := outbox.ClaimNext(ctx, now, lease)
	require.NoError(t, err)
	require.Nil(t, claimed, "a rolled back change has no event")

	require.NoError(t, transactions.WithinTransaction(ctx, func(tx context.Context) error {
		return outbox.Append(tx, event)
	}))
	var winners []*ports.ClaimedEvent
	var guard sync.Mutex
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			got, err := outbox.ClaimNext(ctx, now, lease)
			guard.Lock()
			defer guard.Unlock()
			if err != nil {
				t.Error(err)
			}
			if got != nil {
				winners = append(winners, got)
			}
		})
	}
	group.Wait()
	require.Equal(t, []*ports.ClaimedEvent{{Event: event, Attempts: 1}}, winners)

	// The first dispatcher stopped: the event is due again after its lease.
	later := lease.Add(time.Second)
	second, err := outbox.ClaimNext(ctx, later, later.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, &ports.ClaimedEvent{Event: event, Attempts: 2}, second)
	require.NoError(t, outbox.Complete(ctx, event.ID, 1, later))
	require.Equal(t, "pending", outboxState(t, db), "a late result of the first dispatcher is ignored")

	retryAt := later.Add(2 * time.Minute)
	require.NoError(t, outbox.Fail(ctx, ports.OutboxFailure{EventID: event.ID, Attempts: 2, Reason: "offline", RetryAt: &retryAt, At: later}))
	claimed, err = outbox.ClaimNext(ctx, retryAt.Add(-time.Second), retryAt.Add(time.Minute))
	require.NoError(t, err)
	require.Nil(t, claimed)
	claimed, err = outbox.ClaimNext(ctx, retryAt, retryAt.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, 3, claimed.Attempts)
	require.NoError(t, outbox.Complete(ctx, event.ID, 3, retryAt))
	require.Equal(t, "done", outboxState(t, db))

	require.NoError(t, outbox.DeleteCompletedBefore(ctx, retryAt))
	require.Equal(t, int64(1), tableCount(t, ctx, db, "outbox_events"))
	require.NoError(t, outbox.DeleteCompletedBefore(ctx, retryAt.Add(time.Second)))
	require.Zero(t, tableCount(t, ctx, db, "outbox_events"))
}

func TestOutboxKeepsAbandonedEvents(t *testing.T) {
	ctx, db, transactions := openOutboxDatabase(t)
	outbox, err := operationsgorm.NewOutboxRepository(transactions)
	require.NoError(t, err)
	now := time.Now().UTC().Truncate(time.Microsecond)
	event := events.Event{ID: uuid.NewString(), Name: events.ContentDeleted, AccountID: uuid.NewString(), SubjectID: uuid.NewString(), OccurredAt: now}
	require.NoError(t, outbox.Append(ctx, event))
	_, err = outbox.ClaimNext(ctx, now, now.Add(time.Minute))
	require.NoError(t, err)
	require.NoError(t, outbox.Fail(ctx, ports.OutboxFailure{EventID: event.ID, Attempts: 1, Reason: "gone", At: now}))
	require.NoError(t, outbox.DeleteCompletedBefore(ctx, now.Add(time.Hour)))
	require.Equal(t, "failed", outboxState(t, db))
}

func openOutboxDatabase(t *testing.T) (context.Context, *gorm.DB, *database.TransactionManager) {
	t.Helper()

	if os.Getenv("RUN_DATABASE_INTEGRATION_TESTS") != "1" {
		t.Skip("database integration test is disabled")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	cfg := operationsDatabaseConfig(t)
	require.NoError(t, testsupport.RequireDisposableDatabase(config.Config{
		App: config.AppConfig{Environment: config.Environment(os.Getenv("APP_ENV"))}, Database: cfg,
	}, os.Getenv("ALLOW_TEST_DATABASE_RESET")))
	db, err := database.Open(ctx, cfg)
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	migrator, err := database.NewMigrator(sqlDB, cfg, app.MigrationModules())
	require.NoError(t, err)
	require.NoError(t, migrator.Up(ctx))
	require.NoError(t, db.Exec("DELETE FROM outbox_events").Error)
	transactions, err := database.NewTransactionManager(db)
	require.NoError(t, err)
	return ctx, db, transactions
}

func outboxState(t *testing.T, db *gorm.DB) string {
	t.Helper()

	var state string
	require.NoError(t, db.Table("outbox_events").Select("state").Scan(&state).Error)
	return state
}
