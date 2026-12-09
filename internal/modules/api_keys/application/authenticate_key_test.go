package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/domain"
	"github.com/stretchr/testify/require"
)

func newAuthenticate(t *testing.T, repository *memoryRepository, owners ownersStub, now time.Time) *AuthenticateKey {
	t.Helper()
	useCase, err := NewAuthenticateKey(AuthenticateKeyDependencies{
		Repository: repository, Secrets: secretCodec(), Owners: owners, Now: func() time.Time { return now },
	})
	require.NoError(t, err)
	return useCase
}

func TestAuthenticateKeyAcceptsAValidTokenAndRecordsUse(t *testing.T) {
	t.Parallel()
	repository := newMemoryRepository()
	created := seededKey(t, repository, "owner")

	principal, err := newAuthenticate(t, repository, ownersStub{accountID: "account", active: true}, testNow).Execute(context.Background(), created.Token)

	require.NoError(t, err)
	require.Equal(t, Principal{KeyID: created.Key.ID, AccountID: "account", OwnerUserID: "owner", Scopes: []string{"cms.pages.read.account"}}, principal)
	require.Equal(t, []string{created.Key.ID}, repository.touched)
}

func TestAuthenticateKeyRefusesEveryBadTokenTheSameWay(t *testing.T) {
	t.Parallel()
	repository := newMemoryRepository()
	created := seededKey(t, repository, "owner")
	prefix, _, _ := domain.ParseToken(created.Token)
	good := ownersStub{accountID: "account", active: true}

	cases := map[string]struct {
		token  string
		owners ownersStub
		now    time.Time
		mutate func()
	}{
		"malformed":      {token: "not-a-key", owners: good, now: testNow},
		"unknown prefix": {token: domain.FormatToken("zzzzzzzz", "secret"), owners: good, now: testNow},
		"wrong secret":   {token: domain.FormatToken(prefix, "wrong"), owners: good, now: testNow},
		"owner disabled": {token: created.Token, owners: ownersStub{accountID: "account", active: false}, now: testNow},
		"owner moved":    {token: created.Token, owners: ownersStub{accountID: "elsewhere", active: true}, now: testNow},
		"revoked":        {token: created.Token, owners: good, now: testNow, mutate: func() { repository.keys[created.Key.ID] = repository.keys[created.Key.ID].Revoke(testNow) }},
	}
	for name, testCase := range cases {
		if testCase.mutate != nil {
			testCase.mutate()
		}
		_, err := newAuthenticate(t, repository, testCase.owners, testCase.now).Execute(context.Background(), testCase.token)
		require.ErrorIs(t, err, ErrUnauthenticated, name)
	}
}

func TestAuthenticateKeyRefusesAnExpiredKey(t *testing.T) {
	t.Parallel()
	repository := newMemoryRepository()
	expires := testNow.Add(time.Hour)
	created, err := newCreate(t, repository, &recordingAuditor{}, []string{"cms.pages.read.account"}).Execute(context.Background(), CreateKeyCommand{
		AccountID: "account", ActorUserID: "owner", Name: "k", Scopes: []string{"cms.pages.read.account"}, ExpiresAt: &expires,
	})
	require.NoError(t, err)

	_, err = newAuthenticate(t, repository, ownersStub{accountID: "account", active: true}, expires).Execute(context.Background(), created.Token)

	require.ErrorIs(t, err, ErrUnauthenticated)
}

func TestAuthenticateKeyStillSucceedsWhenLastUsedCannotBeWritten(t *testing.T) {
	t.Parallel()
	repository := newMemoryRepository()
	created := seededKey(t, repository, "owner")
	repository.touchErr = errors.New("db busy")
	var reported error
	useCase, err := NewAuthenticateKey(AuthenticateKeyDependencies{
		Repository: repository, Secrets: secretCodec(), Owners: ownersStub{accountID: "account", active: true},
		Now: func() time.Time { return testNow }, OnTouchFailure: func(err error) { reported = err },
	})
	require.NoError(t, err)

	_, err = useCase.Execute(context.Background(), created.Token)

	require.NoError(t, err)
	require.Error(t, reported)
}

func TestAuthenticateKeyPassesStorageFailuresThrough(t *testing.T) {
	t.Parallel()
	repository := newMemoryRepository()
	created := seededKey(t, repository, "owner")

	_, err := newAuthenticate(t, repository, ownersStub{err: errors.New("db down")}, testNow).Execute(context.Background(), created.Token)

	require.Error(t, err)
	require.NotErrorIs(t, err, ErrUnauthenticated)
}
