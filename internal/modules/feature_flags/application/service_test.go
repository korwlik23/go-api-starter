package application

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/ports"
	"github.com/stretchr/testify/require"
)

var (
	testNow   = time.Date(2026, time.December, 30, 12, 0, 0, 0, time.UTC)
	testActor = Actor{UserID: "admin", RequestID: "req-1"}
)

type memoryRepository struct{ flags map[string]domain.Flag }

func (repository *memoryRepository) List(context.Context) ([]domain.Flag, error) {
	return slices.SortedFunc(maps.Values(repository.flags), func(a, b domain.Flag) int { return strings.Compare(a.Key, b.Key) }), nil
}

func (repository *memoryRepository) Find(_ context.Context, key string) (domain.Flag, error) {
	flag, exists := repository.flags[key]
	if !exists {
		return domain.Flag{}, ports.ErrNotFound
	}
	return flag, nil
}

func (repository *memoryRepository) Create(_ context.Context, flag domain.Flag) error {
	if _, exists := repository.flags[flag.Key]; exists {
		return ports.ErrKeyTaken
	}
	repository.flags[flag.Key] = flag
	return nil
}

func (repository *memoryRepository) Update(_ context.Context, flag domain.Flag, _ int64) error {
	repository.flags[flag.Key] = flag
	return nil
}

func (repository *memoryRepository) Delete(_ context.Context, key string) error {
	delete(repository.flags, key)
	return nil
}

// WithinTransaction restores the stored flags when the operation fails.
func (repository *memoryRepository) WithinTransaction(ctx context.Context, operation func(context.Context) error) error {
	before := maps.Clone(repository.flags)
	err := operation(ctx)
	if err != nil {
		repository.flags = before
	}
	return err
}

type auditorFake struct {
	events []FlagAuditEvent
	err    error
}

func (auditor *auditorFake) RecordFlagEvent(_ context.Context, event FlagAuditEvent) error {
	if auditor.err != nil {
		return auditor.err
	}
	auditor.events = append(auditor.events, event)
	return nil
}

func newTestService(t *testing.T) (*Service, *memoryRepository, *auditorFake) {
	t.Helper()

	repository := &memoryRepository{flags: map[string]domain.Flag{}}
	auditor := &auditorFake{}
	service, err := NewService(Dependencies{
		Repository: repository, Transactions: repository, Auditor: auditor, Now: func() time.Time { return testNow },
	})
	require.NoError(t, err)
	return service, repository, auditor
}

func TestNewServiceRejectsMissingDependencies(t *testing.T) {
	_, err := NewService(Dependencies{})
	require.ErrorIs(t, err, ErrInvalidDependencies)
}

func TestFlagLifecycleIsAudited(t *testing.T) {
	service, repository, auditor := newTestService(t)
	ctx := context.Background()

	created, err := service.Create(ctx, testActor, "beta", domain.Values{Description: "Beta"})
	require.NoError(t, err)
	require.Equal(t, int64(1), created.Version)
	_, err = service.Create(ctx, testActor, "beta", domain.Values{})
	require.ErrorIs(t, err, ports.ErrKeyTaken)

	updated, err := service.Update(ctx, testActor, "beta", domain.Values{Enabled: true, RolloutPercentage: 50}, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), updated.Version)
	_, err = service.Update(ctx, testActor, "beta", domain.Values{}, 1)
	require.ErrorIs(t, err, domain.ErrVersionConflict)
	_, err = service.Update(ctx, testActor, "missing", domain.Values{}, 1)
	require.ErrorIs(t, err, ports.ErrNotFound)

	require.NoError(t, service.Delete(ctx, testActor, "beta"))
	require.ErrorIs(t, service.Delete(ctx, testActor, "beta"), ports.ErrNotFound)
	require.Empty(t, repository.flags)

	actions := make([]string, 0, len(auditor.events))
	for _, event := range auditor.events {
		require.Equal(t, "admin", event.ActorUserID)
		require.Equal(t, "req-1", event.RequestID)
		actions = append(actions, event.Action)
	}
	require.Equal(t, []string{AuditFlagCreated, AuditFlagUpdated, AuditFlagDeleted}, actions)
}

func TestAFailedAuditUndoesTheChange(t *testing.T) {
	service, repository, auditor := newTestService(t)
	auditor.err = errors.New("audit unavailable")
	_, err := service.Create(context.Background(), testActor, "beta", domain.Values{})
	require.ErrorIs(t, err, auditor.err)
	require.Empty(t, repository.flags)
}

func TestChangesNeedAnActor(t *testing.T) {
	service, _, _ := newTestService(t)
	_, err := service.Create(context.Background(), Actor{}, "beta", domain.Values{})
	require.ErrorIs(t, err, ErrInvalidRequest)
}

func TestReadsSeparatePublicFlagsAndDecidePerUser(t *testing.T) {
	service, repository, _ := newTestService(t)
	ctx := context.Background()
	repository.flags["internal"] = domain.Flag{Key: "internal", Enabled: true, RolloutPercentage: 100}
	repository.flags["public-off"] = domain.Flag{Key: "public-off", Public: true}
	repository.flags["public-on"] = domain.Flag{Key: "public-on", Public: true, Enabled: true, RolloutPercentage: 100}

	public, err := service.ListPublic(ctx)
	require.NoError(t, err)
	require.Len(t, public, 2)
	require.Equal(t, "public-off", public[0].Key)
	require.Equal(t, "public-on", public[1].Key)

	decisions, err := service.Evaluate(ctx, "user")
	require.NoError(t, err)
	require.Equal(t, map[string]bool{"internal": true, "public-off": false, "public-on": true}, decisions)
	_, err = service.Evaluate(ctx, " ")
	require.ErrorIs(t, err, ErrInvalidRequest)
}
