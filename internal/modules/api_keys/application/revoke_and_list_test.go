package application

import (
	"context"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/ports"
	"github.com/stretchr/testify/require"
)

func seededKey(t *testing.T, repository *memoryRepository, owner string) CreatedKey {
	t.Helper()
	created, err := newCreate(t, repository, &recordingAuditor{}, []string{"cms.pages.read.account"}).Execute(context.Background(), CreateKeyCommand{
		AccountID: "account", ActorUserID: owner, Name: "k", Scopes: []string{"cms.pages.read.account"},
	})
	require.NoError(t, err)
	return created
}

func TestRevokeKeyAuditsOnceAndIgnoresOtherUsersKeys(t *testing.T) {
	t.Parallel()
	repository, auditor := newMemoryRepository(), &recordingAuditor{}
	created := seededKey(t, repository, "owner")
	useCase, err := NewRevokeKey(RevokeKeyDependencies{Repository: repository, Transactions: immediateTransactions{}, Auditor: auditor, Now: func() time.Time { return testNow }})
	require.NoError(t, err)

	_, err = useCase.Execute(context.Background(), RevokeKeyCommand{AccountID: "account", ActorUserID: "intruder", KeyID: created.Key.ID})
	require.ErrorIs(t, err, ports.ErrNotFound)
	require.Nil(t, repository.keys[created.Key.ID].RevokedAt)

	revoked, err := useCase.Execute(context.Background(), RevokeKeyCommand{AccountID: "account", ActorUserID: "owner", KeyID: created.Key.ID})
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)
	_, err = useCase.Execute(context.Background(), RevokeKeyCommand{AccountID: "account", ActorUserID: "owner", KeyID: created.Key.ID})
	require.NoError(t, err)
	require.Len(t, auditor.events, 1)
	require.Equal(t, AuditKeyRevoked, auditor.events[0].Action)
}

func TestListKeysReturnsOnlyTheCallersKeys(t *testing.T) {
	t.Parallel()
	repository := newMemoryRepository()
	mine := seededKey(t, repository, "owner")
	other := mine.Key
	other.ID, other.OwnerUserID, other.Prefix = "other", "someone-else", "zzzzzzzz"
	repository.keys[other.ID] = other
	useCase, err := NewListKeys(repository)
	require.NoError(t, err)

	keys, err := useCase.Execute(context.Background(), "account", "owner")

	require.NoError(t, err)
	require.Len(t, keys, 1)
	require.Equal(t, mine.Key.ID, keys[0].ID)
}
