package application

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

var admin = Actor{UserID: "user", RequestID: "request"}

func newManager(t *testing.T) (*ManageEndpoints, *memoryEndpoints, *recordedAudit) {
	t.Helper()
	endpoints, audit := &memoryEndpoints{}, &recordedAudit{}
	manager, err := NewManageEndpoints(ManageEndpointsDependencies{
		Endpoints: endpoints, Transactions: plainTransactions{}, Auditor: audit, Secrets: reversibleSecrets{},
		NewID: sequentialIDs(), Random: bytes.NewReader(bytes.Repeat([]byte{1, 2, 3, 4}, 1024)),
		Now: func() time.Time { return testNow },
	})
	require.NoError(t, err)
	return manager, endpoints, audit
}

func hookValues() domain.Values {
	return domain.Values{URL: "https://hooks.example.com", Events: []string{events.ContentPublished}, Enabled: true}
}

func TestCreatingAnEndpointReturnsItsSecretOnce(t *testing.T) {
	t.Parallel()

	manager, endpoints, audit := newManager(t)
	endpoint, secret, err := manager.Create(context.Background(), admin, hookValues())
	require.NoError(t, err)
	require.Contains(t, secret, "whsec_")
	stored, err := reversibleSecrets{}.Open(endpoint.ID, endpoints.items[0].Secret)
	require.NoError(t, err)
	require.Equal(t, secret, stored)
	require.Equal(t, []string{AuditEndpointCreated}, audit.actions())
	require.Equal(t, admin, audit.events[0].Actor)

	rotated, second, err := manager.RotateSecret(context.Background(), admin, endpoint.ID)
	require.NoError(t, err)
	require.Contains(t, second, "whsec_")
	require.EqualValues(t, 2, rotated.Version)
	stored, err = reversibleSecrets{}.Open(endpoint.ID, endpoints.items[0].Secret)
	require.NoError(t, err)
	require.Equal(t, second, stored)
	require.Equal(t, []string{AuditEndpointCreated, AuditSecretRotated}, audit.actions())
}

func TestManagingEndpointsRefusesBadInput(t *testing.T) {
	t.Parallel()

	manager, endpoints, audit := newManager(t)
	values := hookValues()
	values.URL = "https://127.0.0.1"
	_, _, err := manager.Create(context.Background(), admin, values)
	require.ErrorIs(t, err, ErrInvalidTarget)
	_, _, err = manager.Create(context.Background(), Actor{}, hookValues())
	require.ErrorIs(t, err, ErrInvalidRequest)
	require.Empty(t, endpoints.items)

	created, _, err := manager.Create(context.Background(), admin, hookValues())
	require.NoError(t, err)
	_, err = manager.Update(context.Background(), admin, created.ID, values, 1)
	require.ErrorIs(t, err, ErrInvalidTarget)
	_, err = manager.Update(context.Background(), admin, created.ID, hookValues(), 9)
	require.ErrorIs(t, err, domain.ErrVersionConflict)
	_, err = manager.Update(context.Background(), admin, "missing", hookValues(), 1)
	require.ErrorIs(t, err, ports.ErrNotFound)
	require.Len(t, audit.events, 1)

	for len(endpoints.items) < MaximumEndpoints {
		_, _, err = manager.Create(context.Background(), admin, hookValues())
		require.NoError(t, err)
	}
	_, _, err = manager.Create(context.Background(), admin, hookValues())
	require.ErrorIs(t, err, ErrTooManyEndpoints)
}

func TestUpdatingAndDeletingAnEndpointAreAudited(t *testing.T) {
	t.Parallel()

	manager, endpoints, audit := newManager(t)
	created, secret, err := manager.Create(context.Background(), admin, hookValues())
	require.NoError(t, err)
	values := hookValues()
	values.Enabled = false
	updated, err := manager.Update(context.Background(), admin, created.ID, values, 1)
	require.NoError(t, err)
	require.False(t, updated.Enabled)
	stored, err := reversibleSecrets{}.Open(created.ID, endpoints.items[0].Secret)
	require.NoError(t, err)
	require.Equal(t, secret, stored, "an edit keeps the secret")
	require.NoError(t, manager.Delete(context.Background(), admin, created.ID))
	require.ErrorIs(t, manager.Delete(context.Background(), admin, created.ID), ports.ErrNotFound)
	require.Equal(t, []string{AuditEndpointCreated, AuditEndpointUpdated, AuditEndpointDeleted}, audit.actions())
}
