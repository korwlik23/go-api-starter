package gorm

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	gormdb "gorm.io/gorm"
)

type jobConnection struct{ db *gormdb.DB }

func (connection jobConnection) Connection(ctx context.Context) (*gormdb.DB, error) {
	return connection.db.WithContext(ctx), nil
}

func TestCountUnfinishedReportsEveryStateAndSkipsDoneJobs(t *testing.T) {
	t.Parallel()

	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gormdb.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gormdb.Config{DisableAutomaticPing: true})
	require.NoError(t, err)
	repository, err := NewJobRepositoryWithDependencies(jobConnection{db})
	require.NoError(t, err)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT state, COUNT(*) AS total FROM "operation_jobs" WHERE state IN ($1,$2,$3) GROUP BY "state"`)).
		WithArgs("queued", "running", "failed").
		WillReturnRows(sqlmock.NewRows([]string{"state", "total"}).AddRow("queued", 4))

	counts, err := repository.CountUnfinished(context.Background())
	require.NoError(t, err)
	require.Equal(t, map[string]int64{"queued": 4, "running": 0, "failed": 0}, counts)
	require.NoError(t, mock.ExpectationsWereMet())
}
