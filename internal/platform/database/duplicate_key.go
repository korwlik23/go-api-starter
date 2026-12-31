package database

import (
	"errors"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// IsDuplicateKey tells whether a write was refused because a unique value is in use.
func IsDuplicateKey(err error) bool {
	var postgresError *pgconn.PgError
	var mysqlError *mysqldriver.MySQLError
	return errors.Is(err, gorm.ErrDuplicatedKey) ||
		(errors.As(err, &postgresError) && postgresError.Code == "23505") ||
		(errors.As(err, &mysqlError) && mysqlError.Number == 1062)
}
