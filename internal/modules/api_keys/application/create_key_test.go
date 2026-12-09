package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/ports"
	"github.com/stretchr/testify/require"
)

func newCreate(t *testing.T, repository *memoryRepository, auditor *recordingAuditor, granted []string, prefixes ...string) *CreateKey {
	t.Helper()
	ids := make([]string, 10)
	for index := range ids {
		ids[index] = "key-" + string(rune('a'+index))
	}
	dependencies := CreateKeyDependencies{
		Repository: repository, Transactions: immediateTransactions{}, Permissions: grantedStub(granted),
		Auditor: auditor, Secrets: secretCodec(), NewID: sequence(ids...), Now: func() time.Time { return testNow },
	}
	if len(prefixes) > 0 {
		dependencies.NewPrefix = sequence(prefixes...)
	}
	useCase, err := NewCreateKey(dependencies)
	require.NoError(t, err)
	return useCase
}

func TestCreateKeyReturnsTheTokenOnceAndStoresOnlyItsHash(t *testing.T) {
	t.Parallel()
	repository, auditor := newMemoryRepository(), &recordingAuditor{}
	useCase := newCreate(t, repository, auditor, []string{"cms.pages.read.account", "cms.pages.manage.account"})

	created, err := useCase.Execute(context.Background(), CreateKeyCommand{
		AccountID: "account", ActorUserID: "owner", RequestID: "req", Name: " CI deploy ", Scopes: []string{"cms.pages.read.account"},
	})

	require.NoError(t, err)
	prefix, secret, err := domain.ParseToken(created.Token)
	require.NoError(t, err)
	require.Equal(t, created.Key.Prefix, prefix)
	stored := repository.keys[created.Key.ID]
	require.Equal(t, "CI deploy", stored.Name)
	require.True(t, secretCodec().Matches(secret, stored.SecretHash))
	require.NotContains(t, stored.Name+strings.Join(stored.Scopes, ""), secret)
	require.Len(t, auditor.events, 1)
	require.Equal(t, AuditKeyCreated, auditor.events[0].Action)
	require.Equal(t, prefix, auditor.events[0].Prefix)
}

func TestCreateKeyRefusesScopesTheCreatorDoesNotHold(t *testing.T) {
	t.Parallel()
	repository := newMemoryRepository()
	useCase := newCreate(t, repository, &recordingAuditor{}, []string{"cms.pages.read.account"})

	_, err := useCase.Execute(context.Background(), CreateKeyCommand{
		AccountID: "account", ActorUserID: "owner", Name: "x",
		Scopes: []string{"cms.pages.read.account", "cms.pages.manage.account"},
	})

	require.ErrorIs(t, err, ErrScopeNotGranted)
	require.Empty(t, repository.keys)
}

func TestCreateKeyRefusesIdentityAndPermissionScopesEvenIfHeld(t *testing.T) {
	t.Parallel()
	for _, scope := range []string{"identity.users.manage.system", "authorization.roles.manage.account", "accounts.members.manage.account", "api_keys.keys.manage.own"} {
		repository := newMemoryRepository()
		useCase := newCreate(t, repository, &recordingAuditor{}, []string{scope})

		_, err := useCase.Execute(context.Background(), CreateKeyCommand{AccountID: "a", ActorUserID: "o", Name: "x", Scopes: []string{scope}})

		require.ErrorIs(t, err, domain.ErrInvalidKey, scope)
		require.Empty(t, repository.keys, scope)
	}
}

func TestCreateKeyRetriesAPrefixCollision(t *testing.T) {
	t.Parallel()
	repository := newMemoryRepository()
	repository.takenOnce["aaaaaaaa"] = true
	useCase := newCreate(t, repository, &recordingAuditor{}, []string{"cms.pages.read.account"}, "aaaaaaaa", "bbbbbbbb")

	created, err := useCase.Execute(context.Background(), CreateKeyCommand{AccountID: "a", ActorUserID: "o", Name: "x", Scopes: []string{"cms.pages.read.account"}})

	require.NoError(t, err)
	require.Equal(t, "bbbbbbbb", created.Key.Prefix)
}

func TestCreateKeyStoresNothingWhenTheAuditFails(t *testing.T) {
	t.Parallel()
	failing := &recordingAuditor{err: errors.New("audit down")}
	transactional := &rollbackTransactions{}
	repository := newMemoryRepository()
	useCase, err := NewCreateKey(CreateKeyDependencies{
		Repository: repository, Transactions: transactional, Permissions: grantedStub{"cms.pages.read.account"},
		Auditor: failing, Secrets: secretCodec(), NewID: sequence("k1"), Now: func() time.Time { return testNow },
	})
	require.NoError(t, err)

	_, err = useCase.Execute(context.Background(), CreateKeyCommand{AccountID: "a", ActorUserID: "o", Name: "x", Scopes: []string{"cms.pages.read.account"}})

	require.Error(t, err)
	require.True(t, transactional.rolledBack)
}

func TestRandomPrefixMatchesTheTokenFormat(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for range 200 {
		prefix, err := randomPrefix()
		require.NoError(t, err)
		_, _, err = domain.ParseToken(domain.FormatToken(prefix, "secret"))
		require.NoError(t, err)
		seen[prefix] = true
	}
	require.Greater(t, len(seen), 190)
}

type rollbackTransactions struct{ rolledBack bool }

func (transactions *rollbackTransactions) WithinTransaction(ctx context.Context, operation func(context.Context) error) error {
	err := operation(ctx)
	transactions.rolledBack = err != nil
	return err
}

var _ ports.Repository = (*memoryRepository)(nil)
