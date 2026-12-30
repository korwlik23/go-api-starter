package redis_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	identityredis "github.com/korwlik23/go-api-starter/internal/modules/identity/adapters/redis"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/redis"
	"github.com/stretchr/testify/require"
)

func newTestRepository(t *testing.T, server *miniredis.Miniredis, app string) *identityredis.SessionRepository {
	t.Helper()
	client, err := redis.NewClient(config.RedisConfig{Enabled: true, Address: server.Addr()}, app)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	repository, err := identityredis.NewSessionRepository(client)
	require.NoError(t, err)
	return repository
}

func TestSessionsExpireOnTheirOwnAndStayInsideTheApp(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	server := miniredis.RunT(t)
	shop, blog := newTestRepository(t, server, "shop"), newTestRepository(t, server, "blog")
	now := time.Now().UTC().Truncate(time.Microsecond)
	anonymous := contractSession(1, now, identitydomain.SessionStateAnonymous, "")
	signedIn := contractSession(2, now, identitydomain.SessionStateAuthenticated, contractUserID)
	require.NoError(t, shop.Create(ctx, anonymous))
	require.NoError(t, shop.Create(ctx, signedIn))

	_, err := blog.FindByTokenHash(ctx, signedIn.TokenHash)
	require.ErrorIs(t, err, ports.ErrSessionNotFound)
	require.NoError(t, blog.RevokeByUser(ctx, contractUserID, now))
	require.Error(t, shop.Create(ctx, signedIn), "a token hash is never reused")

	server.FastForward(31 * time.Minute)
	for _, session := range []identitydomain.Session{anonymous, signedIn} {
		_, err = shop.FindByTokenHash(ctx, session.TokenHash)
		require.ErrorIs(t, err, ports.ErrSessionNotFound)
	}
}

func TestSessionOutageIsAnErrorNotAMissingSession(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	server := miniredis.RunT(t)
	repository := newTestRepository(t, server, "shop")
	now := time.Now().UTC()
	session := contractSession(1, now, identitydomain.SessionStateAuthenticated, contractUserID)
	server.Close()

	_, err := repository.FindByTokenHash(ctx, session.TokenHash)
	require.ErrorIs(t, err, redis.ErrUnavailable)
	require.NotErrorIs(t, err, ports.ErrSessionNotFound)
	require.ErrorIs(t, repository.Create(ctx, session), redis.ErrUnavailable)
	require.ErrorIs(t, repository.RevokeByUser(ctx, contractUserID, now), redis.ErrUnavailable)
	_, err = repository.ReplacePending(ctx, session.TokenHash, session)
	require.ErrorIs(t, err, redis.ErrUnavailable)
	_, err = repository.RevokeByTokenHash(ctx, session.TokenHash, now)
	require.ErrorIs(t, err, redis.ErrUnavailable)
}

func TestNewSessionRepositoryRequiresAClient(t *testing.T) {
	t.Parallel()

	_, err := identityredis.NewSessionRepository(nil)
	require.Error(t, err)
}
