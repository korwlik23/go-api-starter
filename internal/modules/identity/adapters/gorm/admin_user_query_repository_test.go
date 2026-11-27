package gorm

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestAdminUserQueryRepositoryFindsProfileAndVerificationState(t *testing.T) {
	db, mock := sessionRepositoryDatabase(t)
	repository, err := NewAdminUserQueryRepository(db)
	require.NoError(t, err)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	userID := "018f1f64-7b2a-7c10-8bf2-3c40d5f67586"
	mock.ExpectQuery(`SELECT .*FROM "users".*WHERE id = \$1`).WillReturnRows(sqlmock.NewRows([]string{
		"id", "normalized_email", "status", "authorization_version", "email_verified", "created_at", "updated_at",
	}).AddRow(userID, "person@example.test", "active", int64(1), true, now.Add(-time.Hour), now))
	mock.ExpectQuery(`SELECT .*FROM "user_profiles".*WHERE user_id = \$1`).WillReturnRows(sqlmock.NewRows([]string{
		"user_id", "display_name", "timezone", "preferred_locale", "version", "created_at", "updated_at",
	}).AddRow(userID, "Person", "UTC", "en", int64(2), now.Add(-time.Hour), now))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT memberships.id, memberships.account_id, accounts.slug AS account_slug, memberships.status, memberships.authorization_version, memberships.created_at, memberships.updated_at FROM "memberships" JOIN accounts ON accounts.id = memberships.account_id WHERE memberships.user_id = $1 ORDER BY memberships.created_at DESC,memberships.id DESC`)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "account_id", "account_slug", "status", "authorization_version", "created_at", "updated_at"}))

	detail, err := repository.FindAdminUser(context.Background(), userID)

	require.NoError(t, err)
	require.True(t, detail.EmailVerified)
	require.Equal(t, "Person", detail.Profile.DisplayName)
	require.Equal(t, int64(2), detail.Profile.Version)
	require.Empty(t, detail.Memberships)
	require.NoError(t, mock.ExpectationsWereMet())
}
