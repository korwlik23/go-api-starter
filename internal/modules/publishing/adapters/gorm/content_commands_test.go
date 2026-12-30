package gorm

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
	"github.com/stretchr/testify/require"
)

func TestM3F6ResolveLocaleByTagScansStructuredUUIDProjection(t *testing.T) {
	t.Parallel()

	db, mock := contentRepositoryDatabase(t)
	repository, err := NewContentRepository(db)
	require.NoError(t, err)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id FROM "locales" WHERE tag = $1 LIMIT $2`)).
		WithArgs("th", 1).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("018f1f64-7b2a-7c10-8bf2-3c40d5f67586"))

	encoded, canonical, err := repository.resolveLocaleID(context.Background(), "th")
	require.NoError(t, err)
	require.Equal(t, "018f1f64-7b2a-7c10-8bf2-3c40d5f67586", encoded)
	require.Equal(t, "018f1f64-7b2a-7c10-8bf2-3c40d5f67586", canonical)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestM3A5SoftDeleteMapsStaleTranslationVersionToConflict(t *testing.T) {
	t.Parallel()

	db, mock := contentRepositoryDatabase(t)
	repository, err := NewContentRepository(db)
	require.NoError(t, err)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "content_translations" SET`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	err = repository.SoftDelete(context.Background(), ports.DeleteContentCommand{
		AccountID:       "018f1f64-7b2a-7c10-8bf2-3c40d5f67585",
		ContentID:       "018f1f64-7b2a-7c10-8bf2-3c40d5f67587",
		TranslationID:   "018f1f64-7b2a-7c10-8bf2-3c40d5f67588",
		LocaleID:        "018f1f64-7b2a-7c10-8bf2-3c40d5f67586",
		ExpectedVersion: 2,
		DeletedAt:       time.Date(2026, 8, 2, 10, 0, 0, 0, time.UTC),
	})
	require.ErrorIs(t, err, ports.ErrContentConflict)
	require.NoError(t, mock.ExpectationsWereMet())
}

// The workflow only moves content whose item and translation have the same
// status, so an edit must change both.
func TestUpdateReturnsTheContentItemToTheStatusOfItsTranslation(t *testing.T) {
	t.Parallel()

	db, mock := contentRepositoryDatabase(t)
	repository, err := NewContentRepository(db)
	require.NoError(t, err)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "content_translations" SET`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "content_items" SET "status"=`).
		WithArgs(publishingdomain.StatusDraft, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"content_id"}))

	_, err = repository.Update(context.Background(), ports.UpdateContentCommand{
		AccountID:       "018f1f64-7b2a-7c10-8bf2-3c40d5f67585",
		ContentID:       "018f1f64-7b2a-7c10-8bf2-3c40d5f67587",
		TranslationID:   "018f1f64-7b2a-7c10-8bf2-3c40d5f67588",
		LocaleID:        "018f1f64-7b2a-7c10-8bf2-3c40d5f67586",
		ExpectedVersion: 2,
		Translation:     publishingdomain.ContentTranslation{Status: publishingdomain.StatusDraft},
	})
	require.ErrorIs(t, err, ports.ErrContentNotFound, "the update itself succeeded")
	require.NoError(t, mock.ExpectationsWereMet())
}
