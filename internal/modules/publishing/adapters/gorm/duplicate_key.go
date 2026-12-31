package gorm

import (
	"errors"
	"fmt"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
	gormdb "gorm.io/gorm"
)

// contentWriteError names the one database refusal a user can solve: another
// content has the same key or address.
func contentWriteError(action string, err error) error {
	var postgresError *pgconn.PgError
	var mysqlError *mysqldriver.MySQLError
	if errors.Is(err, gormdb.ErrDuplicatedKey) ||
		(errors.As(err, &postgresError) && postgresError.Code == "23505") ||
		(errors.As(err, &mysqlError) && mysqlError.Number == 1062) {
		return ports.ErrContentAddressTaken
	}
	return fmt.Errorf("%s: %w", action, err)
}
