package redis_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/korwlik23/go-api-starter/internal/app"
	identitygorm "github.com/korwlik23/go-api-starter/internal/modules/identity/adapters/gorm"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	"github.com/korwlik23/go-api-starter/tests/testsupport"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"
)

const (
	contractUserID  = "018f1f64-7b2a-7c10-8bf2-3c40d5f67c41"
	contractOtherID = "018f1f64-7b2a-7c10-8bf2-3c40d5f67c42"
)

func contractSession(seed byte, now time.Time, state identitydomain.SessionState, userID string) identitydomain.Session {
	session := identitydomain.Session{
		ID:    "018f1f64-7b2a-7c10-8bf2-3c40d5f6c1" + string("0123456789abcdef"[seed>>4]) + string("0123456789abcdef"[seed&15]),
		State: state, CreatedAt: now.Add(time.Duration(seed)*time.Millisecond - time.Minute),
		IdleExpiresAt: now.Add(30 * time.Minute), AbsoluteExpiresAt: now.Add(12 * time.Hour),
	}
	session.TokenHash[0], session.TokenHash[31] = 0xc4, seed
	session.CSRFTokenHash[0], session.CSRFTokenHash[31] = 0xc5, seed
	if userID != "" {
		version := int64(3)
		session.UserID, session.AuthorizationVersion = &userID, &version
	}
	return session
}

func TestRedisSessionStoreContract(t *testing.T) {
	t.Parallel()
	verifySessionStore(t, newTestRepository(t, miniredis.RunT(t), "shop"))
}

// The database store runs the same contract inside a transaction that is
// always rolled back.
func TestDatabaseSessionStoreContract(t *testing.T) {
	if os.Getenv("RUN_DATABASE_INTEGRATION_TESTS") != "1" {
		t.Skip("database integration test is disabled")
	}
	cfg, err := config.Load(os.LookupEnv)
	require.NoError(t, err)
	require.NoError(t, testsupport.RequireDisposableDatabase(cfg, os.Getenv("ALLOW_TEST_DATABASE_RESET")))
	db, err := database.Open(context.Background(), cfg.Database)
	require.NoError(t, err)
	connection, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })
	migrator, err := database.NewMigrator(connection, cfg.Database, app.MigrationModules())
	require.NoError(t, err)
	require.NoError(t, migrator.Up(context.Background()))
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { tx.Rollback() })
	insertContractUser(t, tx, contractUserID, "contract-one@example.test")
	insertContractUser(t, tx, contractOtherID, "contract-two@example.test")
	store, err := identitygorm.NewSessionRepository(tx)
	require.NoError(t, err)
	verifySessionStore(t, store)
}

func insertContractUser(t *testing.T, db *gormdb.DB, id, email string) {
	t.Helper()
	encoded, err := databaseid.Encode(db.Dialector.Name(), id)
	require.NoError(t, err)
	now := time.Now().UTC().Truncate(time.Microsecond)
	require.NoError(t, db.Table("users").Create(map[string]any{
		"id": encoded, "normalized_email": email, "status": "active",
		"authorization_version": 3, "created_at": now, "updated_at": now,
	}).Error)
}

func verifySessionStore(t *testing.T, store ports.SessionStore) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	const authenticated, pending = identitydomain.SessionStateAuthenticated, identitydomain.SessionStateMFAPending
	usable := func(session identitydomain.Session) bool {
		found, err := store.FindByTokenHash(ctx, session.TokenHash)
		if err != nil {
			require.ErrorIs(t, err, ports.ErrSessionNotFound)
			return false
		}
		return found.ValidateAt(now) == nil
	}
	create := func(seed byte, state identitydomain.SessionState, userID string) identitydomain.Session {
		session := contractSession(seed, now, state, userID)
		require.NoError(t, store.Create(ctx, session))
		return session
	}
	ids := func(userID string) []string {
		sessions, err := store.ListActiveByUser(ctx, userID, now)
		require.NoError(t, err)
		result := make([]string, 0, len(sessions))
		for _, session := range sessions {
			result = append(result, session.ID)
		}
		return result
	}
	revoked := func(done bool, err error) bool {
		require.NoError(t, err)
		return done
	}

	// Every field survives a round trip, with and without a user.
	anonymous := create(1, identitydomain.SessionStateAnonymous, "")
	first := create(2, authenticated, contractUserID)
	for _, want := range []identitydomain.Session{anonymous, first} {
		got, err := store.FindByTokenHash(ctx, want.TokenHash)
		require.NoError(t, err)
		require.True(t, want.CreatedAt.Equal(got.CreatedAt) && want.IdleExpiresAt.Equal(got.IdleExpiresAt) &&
			want.AbsoluteExpiresAt.Equal(got.AbsoluteExpiresAt))
		got.CreatedAt, got.IdleExpiresAt, got.AbsoluteExpiresAt = want.CreatedAt, want.IdleExpiresAt, want.AbsoluteExpiresAt
		require.Equal(t, want, got)
	}
	_, err := store.FindByTokenHash(ctx, contractSession(99, now, authenticated, "").TokenHash)
	require.ErrorIs(t, err, ports.ErrSessionNotFound)

	// A user sees only their own live sessions, newest first.
	second := create(3, authenticated, contractUserID)
	other := create(4, authenticated, contractOtherID)
	require.Equal(t, []string{second.ID, first.ID}, ids(contractUserID))
	late, err := store.ListActiveByUser(ctx, contractUserID, now.Add(31*time.Minute))
	require.NoError(t, err)
	require.Empty(t, late)

	// The CSRF token changes only while the session is live.
	csrf := identitydomain.TokenHash{7}
	require.True(t, revoked(store.ReplaceCSRFTokenHash(ctx, first.TokenHash, csrf, now)))
	require.False(t, revoked(store.ReplaceCSRFTokenHash(ctx, first.TokenHash, csrf, now.Add(31*time.Minute))))
	found, err := store.FindByTokenHash(ctx, first.TokenHash)
	require.NoError(t, err)
	require.Equal(t, csrf, found.CSRFTokenHash)

	// Signing out one session needs its owner and works once.
	require.False(t, revoked(store.RevokeOwnedByID(ctx, contractOtherID, first.ID, now)))
	require.True(t, usable(first))
	require.True(t, revoked(store.RevokeOwnedByID(ctx, contractUserID, first.ID, now)))
	require.False(t, revoked(store.RevokeOwnedByID(ctx, contractUserID, first.ID, now)))
	require.False(t, usable(first))
	require.False(t, revoked(store.ReplaceCSRFTokenHash(ctx, first.TokenHash, csrf, now)))
	require.True(t, revoked(store.RevokeByTokenHash(ctx, anonymous.TokenHash, now)))
	require.False(t, revoked(store.RevokeByTokenHash(ctx, anonymous.TokenHash, now)))
	require.False(t, usable(anonymous))

	// A rotated session is replaced exactly once.
	rotated := contractSession(5, now, authenticated, contractUserID)
	require.NoError(t, store.Rotate(ctx, second.TokenHash, rotated))
	require.ErrorIs(t, store.Rotate(ctx, second.TokenHash, contractSession(6, now, authenticated, contractUserID)),
		ports.ErrSessionRotationConflict)
	require.False(t, usable(second))
	require.True(t, usable(rotated))
	require.Equal(t, []string{rotated.ID}, ids(contractUserID))

	// Only a pending session can be promoted by MFA, and only once.
	waiting := create(7, pending, contractUserID)
	promoted := contractSession(8, now, authenticated, contractUserID)
	require.False(t, revoked(store.ReplacePending(ctx, rotated.TokenHash, promoted)))
	require.True(t, usable(rotated))
	require.True(t, revoked(store.ReplacePending(ctx, waiting.TokenHash, promoted)))
	require.False(t, revoked(store.ReplacePending(ctx, waiting.TokenHash, contractSession(9, now, authenticated, contractUserID))))
	require.False(t, usable(waiting))
	require.True(t, usable(promoted))

	// Revoking a user ends all their sessions and nobody else's.
	require.NoError(t, store.RevokeByUser(ctx, contractUserID, now))
	require.False(t, usable(rotated))
	require.False(t, usable(promoted))
	require.Empty(t, ids(contractUserID))
	require.True(t, usable(other))
	require.NoError(t, store.RevokeByUser(ctx, contractUserID, now))

	for _, limit := range []int{0, 10_001} {
		_, err = store.PurgeExpired(ctx, now, limit)
		require.ErrorIs(t, err, ports.ErrInvalidPurgeLimit)
	}
	_, err = store.PurgeExpired(ctx, now, 100)
	require.NoError(t, err)
	require.True(t, usable(other))
}
