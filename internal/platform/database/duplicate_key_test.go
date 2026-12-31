package database

import (
	"errors"
	"fmt"
	"testing"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

func TestIsDuplicateKeyKnowsEveryDatabase(t *testing.T) {
	t.Parallel()

	require.True(t, IsDuplicateKey(fmt.Errorf("write: %w", &pgconn.PgError{Code: "23505"})))
	require.True(t, IsDuplicateKey(fmt.Errorf("write: %w", &mysqldriver.MySQLError{Number: 1062})))
	require.False(t, IsDuplicateKey(&pgconn.PgError{Code: "23503"}))
	require.False(t, IsDuplicateKey(errors.New("offline")))
}
