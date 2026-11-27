package gorm

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/stretchr/testify/require"
)

func TestRegistrationRepositoryCreatesPendingUserProfileAndEncryptedActivation(t *testing.T) {
	db, mock := sessionRepositoryDatabase(t)
	repository, err := NewRegistrationRepository(db)
	require.NoError(t, err)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	command := registrationFixture(now)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "users"`)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "user_profiles"`)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "one_time_tokens"`)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "one_time_token_deliveries"`)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	require.NoError(t, repository.CreateUnverifiedUser(context.Background(), command))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRegistrationRepositoryMapsDuplicateEmailToConflict(t *testing.T) {
	db, mock := sessionRepositoryDatabase(t)
	repository, err := NewRegistrationRepository(db)
	require.NoError(t, err)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO "users"`)).
		WillReturnError(&pgconn.PgError{Code: "23505", ConstraintName: "users_normalized_email_unique"})
	mock.ExpectRollback()

	err = repository.CreateUnverifiedUser(context.Background(), registrationFixture(time.Now().UTC()))
	require.ErrorIs(t, err, ports.ErrActivationEmailConflict)
	require.NoError(t, mock.ExpectationsWereMet())
}

func registrationFixture(now time.Time) ports.CreateUnverifiedUserCommand {
	userID := "018f1f64-7b2a-7c10-8bf2-3c40d5f67586"
	tokenID := "018f1f64-7b2a-7c10-8bf2-3c40d5f67585"
	expiresAt := now.Add(time.Hour)
	return ports.CreateUnverifiedUserCommand{
		User: identitydomain.User{
			ID: userID, Email: "person@example.test", Status: identitydomain.UserStatusActive,
			AuthorizationVersion: 1, CreatedAt: now, UpdatedAt: now,
		},
		Profile: identitydomain.Profile{
			UserID: userID, DisplayName: "Person", Timezone: "UTC", Version: 1,
			CreatedAt: now, UpdatedAt: now,
		},
		Token: identitydomain.OneTimeToken{
			ID: tokenID, UserID: userID, Purpose: identitydomain.OneTimeTokenPurposeUserActivation,
			TokenHash: identitydomain.TokenHash{0x41}, HashVersion: 1, HashKeyVersion: 2,
			CreatedAt: now, ExpiresAt: expiresAt,
		},
		Delivery: identitydomain.EncryptedTokenDelivery{
			TokenID: tokenID, KeyVersion: 3, Nonce: []byte("123456789012"),
			Ciphertext: []byte("encrypted-token-and-recipient"), CreatedAt: now, ExpiresAt: expiresAt,
		},
	}
}
