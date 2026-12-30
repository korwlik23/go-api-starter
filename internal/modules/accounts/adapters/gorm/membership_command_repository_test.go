package gorm

import (
	"context"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	accountsdomain "github.com/korwlik23/go-api-starter/internal/modules/accounts/domain"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	gormdb "gorm.io/gorm"
)

const (
	commandAccountID    = "018f1f64-7b2a-7c10-8bf2-3c40d5f67580"
	commandMembershipID = "018f1f64-7b2a-7c10-8bf2-3c40d5f67581"
	commandUserID       = "018f1f64-7b2a-7c10-8bf2-3c40d5f67582"
)

func storedID(t *testing.T, dialect, id string) any {
	t.Helper()
	if dialect == "postgres" {
		return id
	}
	value, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	require.NoError(t, err)
	return value
}

type revokerSpy struct {
	users []string
	err   error
}

func (spy *revokerSpy) bind(*gormdb.DB) SessionRevoker {
	return spy
}

func (spy *revokerSpy) RevokeByUser(_ context.Context, userID string, _ time.Time) error {
	spy.users = append(spy.users, userID)
	return spy.err
}

func membershipCommandRepository(t *testing.T, dialect string, sessions *revokerSpy) (*MembershipCommandRepository, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	var dialector gormdb.Dialector = postgres.New(postgres.Config{Conn: sqlDB})
	if dialect == "mysql" {
		dialector = mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true})
	}
	db, err := gormdb.Open(dialector, &gormdb.Config{DisableAutomaticPing: true, SkipDefaultTransaction: true})
	require.NoError(t, err)
	repository, err := NewMembershipCommandRepository(db, sessions.bind)
	require.NoError(t, err)

	created := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`SELECT .* FROM .memberships.`).WillReturnRows(sqlmock.NewRows([]string{
		"id", "account_id", "account_slug", "user_id", "user_email", "status", "authorization_version", "created_at", "updated_at",
	}).AddRow(storedID(t, dialect, commandMembershipID), storedID(t, dialect, commandAccountID), "personal",
		storedID(t, dialect, commandUserID), "person@example.test", "active", int64(1), created, created))
	mock.ExpectExec(`UPDATE .memberships.`).WillReturnResult(sqlmock.NewResult(0, 1))
	return repository, mock
}

func TestDisablingAMembershipInvalidatesTheUsersSessions(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	for _, dialect := range []string{"postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			sessions := &revokerSpy{}
			repository, mock := membershipCommandRepository(t, dialect, sessions)
			userID := storedID(t, dialect, commandUserID)
			mock.ExpectExec(`UPDATE .users. SET .authorization_version.=authorization_version \+ 1`).
				WithArgs(userID).WillReturnResult(sqlmock.NewResult(0, 1))

			view, err := repository.UpdateMembershipStatus(context.Background(), commandAccountID, commandMembershipID,
				1, accountsdomain.MembershipStatusDisabled, now)
			require.NoError(t, err)
			require.Equal(t, commandUserID, view.UserID)
			require.Equal(t, []string{commandUserID}, sessions.users)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestDisablingAMembershipFailsWhenTheUserIsNotInvalidated(t *testing.T) {
	t.Parallel()

	repository, mock := membershipCommandRepository(t, "postgres", &revokerSpy{})
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "users"`)).WillReturnResult(sqlmock.NewResult(0, 0))
	_, err := repository.UpdateMembershipStatus(context.Background(), commandAccountID, commandMembershipID,
		1, accountsdomain.MembershipStatusDisabled, time.Now())
	require.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDisablingAMembershipFailsWhenSessionsCannotBeRevoked(t *testing.T) {
	t.Parallel()

	outage := errors.New("session store unavailable")
	repository, mock := membershipCommandRepository(t, "postgres", &revokerSpy{err: outage})
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "users"`)).WillReturnResult(sqlmock.NewResult(0, 1))
	_, err := repository.UpdateMembershipStatus(context.Background(), commandAccountID, commandMembershipID,
		1, accountsdomain.MembershipStatusDisabled, time.Now())
	require.ErrorIs(t, err, outage)
}
