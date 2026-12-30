package application

import (
	"context"
	"errors"
	"testing"
	"time"

	mediadomain "github.com/korwlik23/go-api-starter/internal/modules/media/domain"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

type transactionKey struct{}

type transactorFake struct{ result error }

func (fake *transactorFake) WithinTransaction(ctx context.Context, operation func(context.Context) error) error {
	fake.result = operation(context.WithValue(ctx, transactionKey{}, true))
	return fake.result
}

type publisherFake struct {
	err           error
	published     []events.Event
	inTransaction bool
}

func (fake *publisherFake) Publish(ctx context.Context, event events.Event) error {
	fake.published = append(fake.published, event)
	fake.inTransaction = ctx.Value(transactionKey{}) != nil
	return fake.err
}

func TestFinalizeStoresItsEventInTheSameTransaction(t *testing.T) {
	t.Parallel()

	offline := errors.New("outbox unavailable")
	for _, failure := range []error{nil, offline} {
		now := time.Date(2026, 8, 2, 11, 0, 0, 0, time.UTC)
		body := []byte("\x89PNG\r\n\x1a\n")
		upload := testUpload(now, "image/png", int64(len(body)), mediadomain.SHA256Hex(body))
		transactions, publisher := &transactorFake{}, &publisherFake{err: failure}
		service, err := NewService(Dependencies{
			Repository: &assetRepositoryFake{upload: &upload}, Storage: &storageFake{openBody: body}, Auditor: &mediaAuditorFake{},
			Transactions: transactions, Events: publisher, Now: func() time.Time { return now },
			NewID: func() (string, error) { return "018f1f64-7b2a-7c10-8bf2-3c40d5f67590", nil },
		})
		require.NoError(t, err)
		_, err = service.FinalizeUpload(context.Background(), FinalizeUploadInput{
			AccountID: upload.AccountID, ActorUserID: "018f1f64-7b2a-7c10-8bf2-3c40d5f67587", RequestID: "req-6",
			UploadID: upload.ID, ExpectedVersion: 1,
		})
		require.ErrorIs(t, err, failure)
		require.ErrorIs(t, transactions.result, failure, "a lost event rolls the asset back")
		require.True(t, publisher.inTransaction)
		require.Equal(t, []events.Event{{
			Name: events.MediaFinalized, AccountID: upload.AccountID, SubjectID: "018f1f64-7b2a-7c10-8bf2-3c40d5f67590",
		}}, publisher.published)
	}
}
