package database

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	postgresgorm "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const privateValue = "person@example.test"

func queryLog(t *testing.T, prepare func(*sqlmock.ExpectedQuery)) string {
	t.Helper()

	pool, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	var output bytes.Buffer
	db, err := gorm.Open(postgresgorm.New(postgresgorm.Config{Conn: pool}), &gorm.Config{
		DisableAutomaticPing: true, Logger: newQueryLogger(&output),
	})
	require.NoError(t, err)
	prepare(mock.ExpectQuery("SELECT"))
	var row struct{ ID string }
	_ = db.Table("users").Where("normalized_email = ?", privateValue).Take(&row).Error
	require.NoError(t, mock.ExpectationsWereMet())
	return output.String()
}

func TestQueryLogIgnoresRowsThatDoNotExist(t *testing.T) {
	t.Parallel()

	require.Empty(t, queryLog(t, func(query *sqlmock.ExpectedQuery) {
		query.WillReturnRows(sqlmock.NewRows([]string{"id"}))
	}))
}

func TestQueryLogReportsFailuresWithoutValues(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		err  error
		want string
	}{
		"mysql": {
			&mysql.MySQLError{Number: 1062, Message: "Duplicate entry '" + privateValue + "' for key 'users_email'"},
			"mysql error 1062",
		},
		"postgres": {
			&pgconn.PgError{Code: "23505", ConstraintName: "users_email", Message: "bad value " + privateValue},
			"postgres error 23505 users_email",
		},
		"other": {errors.New("connection reset"), "connection reset"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			output := queryLog(t, func(query *sqlmock.ExpectedQuery) { query.WillReturnError(test.err) })
			require.Contains(t, output, test.want)
			require.Contains(t, output, "normalized_email = $1")
			require.NotContains(t, output, privateValue)
		})
	}
}

func TestQueryLogReportsSlowQueriesWithoutValues(t *testing.T) {
	t.Parallel()

	output := queryLog(t, func(query *sqlmock.ExpectedQuery) {
		query.WillDelayFor(slowQueryThreshold + 50*time.Millisecond).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("1"))
	})
	require.Contains(t, output, "slow query")
	require.Contains(t, output, "normalized_email = $1")
	require.NotContains(t, output, privateValue)
}
