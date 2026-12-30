package database

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/utils"
)

const slowQueryThreshold = 200 * time.Millisecond

// queryLogger reports failed and slow queries without the values in them.
// Those values are emails, password hashes and token hashes. A row that does
// not exist is a normal answer and is not logged.
type queryLogger struct {
	output *log.Logger
}

func newQueryLogger(output io.Writer) logger.Interface {
	return queryLogger{output: log.New(output, "", log.LstdFlags)}
}

func (queries queryLogger) LogMode(logger.LogLevel) logger.Interface { return queries }

func (queryLogger) Info(context.Context, string, ...any) {}

func (queries queryLogger) Warn(_ context.Context, message string, _ ...any) {
	queries.output.Printf("database warning: %s", message)
}

func (queries queryLogger) Error(_ context.Context, message string, _ ...any) {
	queries.output.Printf("database error: %s", message)
}

// ParamsFilter makes gorm build log text with placeholders instead of values.
func (queryLogger) ParamsFilter(_ context.Context, sql string, _ ...any) (string, []any) {
	return sql, nil
}

func (queries queryLogger) Trace(_ context.Context, begin time.Time, statement func() (string, int64), err error) {
	elapsed := time.Since(begin)
	var problem string
	switch {
	case err != nil && !errors.Is(err, gorm.ErrRecordNotFound):
		problem = "query failed: " + describeQueryError(err)
	case err == nil && elapsed > slowQueryThreshold:
		problem = "slow query"
	default:
		return
	}
	sql, rows := statement()
	queries.output.Printf("%s %s [%dms] [rows:%d] %s", utils.FileWithLineNum(), problem, elapsed.Milliseconds(), rows, sql)
}

// describeQueryError drops server messages, which can quote the rejected value.
func describeQueryError(err error) string {
	var mysqlError *mysql.MySQLError
	if errors.As(err, &mysqlError) {
		return fmt.Sprintf("mysql error %d", mysqlError.Number)
	}
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) {
		return fmt.Sprintf("postgres error %s %s", postgresError.Code, postgresError.ConstraintName)
	}
	return err.Error()
}
