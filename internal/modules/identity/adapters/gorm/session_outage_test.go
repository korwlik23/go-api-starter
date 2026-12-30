package gorm

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"
)

var errSessionOutage = errors.New("session store unavailable")

type brokenSessions struct{}

func (brokenSessions) Create(context.Context, identitydomain.Session) error { return errSessionOutage }
func (brokenSessions) ReplacePending(context.Context, identitydomain.TokenHash, identitydomain.Session) (bool, error) {
	return false, errSessionOutage
}
func (brokenSessions) RevokeByUser(context.Context, string, time.Time) error { return errSessionOutage }

// A code or token must stay usable when the session it should open cannot be
// stored outside the database.
func TestSessionStoreFailureRollsBackTheDatabaseChange(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	userID, version := "018f1f64-7b2a-7c10-8bf2-3c40d5f67586", int64(2)
	replacement := identitydomain.Session{UserID: &userID, AuthorizationVersion: &version, CreatedAt: now}
	bind := func(*gormdb.DB) ports.SessionWriter { return brokenSessions{} }
	for name, test := range map[string]struct {
		tables []string
		change func(db *gormdb.DB) error
	}{
		"totp": {[]string{"mfa_totp_credentials"}, func(db *gormdb.DB) error {
			repository, err := NewMFARepository(db, bind)
			require.NoError(t, err)
			return repository.CompleteTOTP(context.Background(), userID, 5, identitydomain.TokenHash{1}, replacement)
		}},
		"recovery code": {[]string{"mfa_recovery_codes"}, func(db *gormdb.DB) error {
			repository, err := NewMFARepository(db, bind)
			require.NoError(t, err)
			return repository.CompleteRecoveryCode(context.Background(), userID, [32]byte{1}, identitydomain.TokenHash{1}, replacement)
		}},
		"password reset": {[]string{"one_time_tokens", "password_credentials", "users"}, func(db *gormdb.DB) error {
			repository, err := NewOneTimeTokenRepository(db, bind)
			require.NoError(t, err)
			return repository.CompletePasswordReset(context.Background(), ports.CompletePasswordResetCommand{
				TokenID: userID, HashVersion: 1, NewPasswordHash: "hash", Now: now, Replacement: replacement,
			})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			db, mock := sessionRepositoryDatabase(t)
			mock.ExpectBegin()
			for _, table := range test.tables {
				mock.ExpectExec(`UPDATE "` + table + `"`).WillReturnResult(sqlmock.NewResult(0, 1))
			}
			mock.ExpectRollback()
			require.ErrorIs(t, test.change(db), errSessionOutage)
		})
	}
}
