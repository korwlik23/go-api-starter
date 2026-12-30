package gorm

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"
)

func TestAdminUserCommandRepositoryUpdatesProfileAndStatusWithBothVersions(t *testing.T) {
	db, mock := sessionRepositoryDatabase(t)
	repository, err := NewTransactionalAdminUserCommandRepository(
		adminLifecycleConnectionProvider{db: db}, "postgres", DatabaseSessions,
	)
	require.NoError(t, err)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	userID := "018f1f64-7b2a-7c10-8bf2-3c40d5f67586"
	userRows := sqlmock.NewRows([]string{
		"id", "normalized_email", "status", "authorization_version", "created_at", "updated_at",
	}).AddRow(userID, "person@example.test", "active", int64(1), now.Add(-time.Hour), now.Add(-time.Hour))
	profileRows := sqlmock.NewRows([]string{
		"user_id", "display_name", "timezone", "preferred_locale", "version", "created_at", "updated_at",
	}).AddRow(userID, "Person", "UTC", "", int64(1), now.Add(-time.Hour), now.Add(-time.Hour))
	mock.ExpectQuery(`SELECT .* FROM "users".*FOR UPDATE`).WillReturnRows(userRows)
	mock.ExpectQuery(`SELECT .* FROM "user_profiles"`).WillReturnRows(profileRows)
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "user_profiles"`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "users"`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "sessions"`)).WillReturnResult(sqlmock.NewResult(0, 2))

	updatedUser, updatedProfile, err := repository.UpdateAdminUser(context.Background(), ports.UpdateAdminUserCommand{
		UserID: userID, ExpectedAuthorizationVersion: 1, ExpectedProfileVersion: 1,
		Status: identitydomain.UserStatusDisabled,
		Profile: identitydomain.Profile{UserID: userID, DisplayName: "Updated", Timezone: "Europe/Paris",
			PreferredLocale: "en", Version: 2, CreatedAt: now.Add(-time.Hour), UpdatedAt: now},
		Now: now,
	})
	require.NoError(t, err)
	require.Equal(t, identitydomain.UserStatusDisabled, updatedUser.Status)
	require.Equal(t, int64(2), updatedUser.AuthorizationVersion)
	require.Equal(t, "Updated", updatedProfile.DisplayName)
	require.Equal(t, int64(2), updatedProfile.Version)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAdminUserCommandRepositoryIssuesResetTokenAndRevokesSessions(t *testing.T) {
	db, mock := sessionRepositoryDatabase(t)
	repository, err := NewTransactionalAdminUserCommandRepository(
		adminLifecycleConnectionProvider{db: db}, "postgres", DatabaseSessions,
	)
	require.NoError(t, err)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	userID := "018f1f64-7b2a-7c10-8bf2-3c40d5f67586"
	verifiedAt := now.Add(-time.Hour)
	userRows := sqlmock.NewRows([]string{
		"id", "normalized_email", "status", "authorization_version", "email_verified_at", "created_at", "updated_at",
	}).AddRow(userID, "person@example.test", "active", int64(1), verifiedAt, now.Add(-time.Hour), now.Add(-time.Hour))
	mock.ExpectQuery(`SELECT .* FROM "users".*FOR UPDATE`).WillReturnRows(userRows)
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "one_time_tokens"`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "one_time_tokens"`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "one_time_token_deliveries"`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "users"`)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE "sessions"`)).WillReturnResult(sqlmock.NewResult(0, 3))
	command := ports.IssueAdminPasswordResetCommand{
		UserID: userID, ExpectedAuthorizationVersion: 1, Now: now,
		Token: identitydomain.OneTimeToken{
			ID: "018f1f64-7b2a-7c10-8bf2-3c40d5f67585", UserID: userID,
			Purpose: identitydomain.OneTimeTokenPurposePasswordReset, TokenHash: identitydomain.TokenHash{0x41},
			HashVersion: 1, HashKeyVersion: 2, CreatedAt: now, ExpiresAt: now.Add(time.Hour),
		},
		Delivery: identitydomain.EncryptedTokenDelivery{
			TokenID: "018f1f64-7b2a-7c10-8bf2-3c40d5f67585", KeyVersion: 3,
			Nonce: []byte("123456789012"), Ciphertext: []byte("encrypted reset token"),
			CreatedAt: now, ExpiresAt: now.Add(time.Hour),
		},
	}
	require.NoError(t, repository.IssueAdminPasswordReset(context.Background(), command))
	require.NoError(t, mock.ExpectationsWereMet())
}

type adminLifecycleConnectionProvider struct{ db *gormdb.DB }

func (provider adminLifecycleConnectionProvider) Connection(ctx context.Context) (*gormdb.DB, error) {
	return provider.db.WithContext(ctx).Session(&gormdb.Session{SkipDefaultTransaction: true}), nil
}
