package application

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
	"github.com/stretchr/testify/require"
)

// world is a section, a store and the rest of the application in memory.
type world struct {
	values    map[string]string
	broken    error
	forbidden string
	transfer  *domain.Transfer
	stored    int64
	audited   []string
	lost      bool
}

type pair struct{ Key, Value string }

func (*world) Name() string            { return "content" }
func (*world) ReadPermission() string  { return "read" }
func (*world) WritePermission() string { return "write" }

func (state *world) Export(context.Context, domain.Actor) ([]json.RawMessage, error) {
	return []json.RawMessage{json.RawMessage(`{"Key":"a","Value":"1"}`)}, state.broken
}

func (state *world) Compare(_ context.Context, _ domain.Actor, entry json.RawMessage) (domain.ReportItem, error) {
	var wanted pair
	if err := json.Unmarshal(entry, &wanted); err != nil {
		return domain.ReportItem{}, ports.Problem(domain.NoteInvalid)
	}
	item := domain.ReportItem{Key: wanted.Key, Outcome: domain.OutcomeCreate}
	if current, exists := state.values[wanted.Key]; exists {
		item.Outcome = domain.OutcomeConflict
		if current == wanted.Value {
			item.Outcome = domain.OutcomeUnchanged
		}
	}
	return item, nil
}

func (state *world) Apply(_ context.Context, _ domain.Actor, entry json.RawMessage) error {
	var wanted pair
	_ = json.Unmarshal(entry, &wanted)
	if state.broken != nil && wanted.Key == "b" {
		return state.broken
	}
	state.values[wanted.Key] = wanted.Value
	return nil
}

func (state *world) WithinTransaction(ctx context.Context, operation func(context.Context) error) error {
	return operation(ctx)
}

func (state *world) Allowed(_ context.Context, _ domain.Actor, permission string) (bool, error) {
	return permission != state.forbidden, nil
}

func (state *world) RecordTransfer(_ context.Context, action string, _ domain.Transfer) error {
	state.audited = append(state.audited, action)
	return nil
}

func (state *world) Create(_ context.Context, transfer domain.Transfer) error {
	state.transfer = &transfer
	return nil
}
func (state *world) Count(context.Context, string) (int64, error) { return state.stored, nil }
func (state *world) List(context.Context, string, domain.Kind, int) ([]domain.Transfer, error) {
	return []domain.Transfer{*state.transfer}, nil
}
func (state *world) Find(context.Context, string, domain.Kind, string) (domain.Transfer, error) {
	return *state.transfer, nil
}
func (state *world) Confirm(_ context.Context, _ string, _ domain.Actor, overwrite bool, _ time.Time) (bool, error) {
	waiting := state.transfer.Status == domain.StatusReviewed
	state.transfer.Status, state.transfer.Overwrite = domain.StatusQueued, overwrite
	return waiting, nil
}
func (state *world) Claim(context.Context, time.Time, time.Time) (*domain.Transfer, error) {
	if state.transfer == nil || (state.transfer.Status != domain.StatusQueued && state.transfer.Status != domain.StatusRunning) {
		return nil, nil
	}
	state.transfer.Status = domain.StatusRunning
	state.transfer.Attempts++
	claimed := *state.transfer
	return &claimed, nil
}
func (state *world) Finish(_ context.Context, transfer domain.Transfer) (bool, error) {
	if !state.lost {
		state.transfer = &transfer
	}
	return !state.lost, nil
}
func (*world) DeleteExpired(context.Context, time.Time) error { return nil }

func newWorld(t *testing.T) (*world, *Service) {
	t.Helper()

	state := &world{values: map[string]string{}}
	service, err := NewService(Dependencies{
		Sections: []ports.Section{state}, Transfers: state, Transactions: state, Authorizer: state, Auditor: state,
		NewID: func() (string, error) { return "transfer", nil }, Now: time.Now,
	})
	require.NoError(t, err)
	return state, service
}

func file(t *testing.T, entries ...string) []byte {
	t.Helper()

	sections := domain.Sections{}
	for _, entry := range entries {
		sections["content"] = append(sections["content"], json.RawMessage(entry))
	}
	content, _, err := domain.Seal(sections, time.Now())
	require.NoError(t, err)
	return content
}

func TestAReviewChangesNothingAndAnInterruptedImportContinues(t *testing.T) {
	t.Parallel()

	state, service := newWorld(t)
	state.values["c"] = "mine"
	review, err := service.ReviewImport(t.Context(), domain.Actor{}, file(t,
		`{"Key":"a","Value":"1"}`, `{"Key":"b","Value":"2"}`, `{"Key":"c","Value":"3"}`, `7`))
	require.NoError(t, err)
	require.Len(t, review.Report, 4)
	require.Equal(t, map[string]string{"c": "mine"}, state.values)
	require.NoError(t, service.Run(t.Context()), "a review waits for a person")
	require.Equal(t, map[string]string{"c": "mine"}, state.values)

	_, err = service.ConfirmImport(t.Context(), domain.Actor{}, "transfer", false)
	require.NoError(t, err)
	_, err = service.ConfirmImport(t.Context(), domain.Actor{}, "transfer", true)
	require.ErrorIs(t, err, domain.ErrTransferState)
	state.transfer.Status, state.transfer.Overwrite = domain.StatusQueued, false

	state.broken = errors.New("database is away")
	require.ErrorIs(t, service.Run(t.Context()), state.broken)
	require.Equal(t, domain.StatusRunning, state.transfer.Status)
	state.broken = nil
	require.NoError(t, service.Run(t.Context()))
	require.Equal(t, domain.StatusDone, state.transfer.Status)
	require.Equal(t, map[string]string{"a": "1", "b": "2", "c": "mine"}, state.values)
	require.Equal(t, domain.OutcomeUnchanged, state.transfer.Report[0].Outcome)
	require.Equal(t, domain.OutcomeBlocked, state.transfer.Report[3].Outcome)
}

func TestATransferThatKeepsFailingStops(t *testing.T) {
	t.Parallel()

	state, service := newWorld(t)
	_, err := service.StartExport(t.Context(), domain.Actor{})
	require.NoError(t, err)
	state.broken = errors.New("database is away")
	for range maxAttempts {
		require.Error(t, service.Run(t.Context()))
	}
	require.Equal(t, domain.StatusFailed, state.transfer.Status)
	require.Equal(t, "unavailable", state.transfer.Failure)
	_, err = service.ExportFile(t.Context(), "", "transfer")
	require.ErrorIs(t, err, domain.ErrTransferState)
}

func TestAWorkerThatLostItsTransferRecordsNothing(t *testing.T) {
	t.Parallel()

	state, service := newWorld(t)
	_, err := service.StartExport(t.Context(), domain.Actor{})
	require.NoError(t, err)
	state.lost = true
	require.NoError(t, service.Run(t.Context()))
	require.Equal(t, []string{"transfers.export.requested"}, state.audited)
}

func TestATransferNeedsThePermissionOfEverySection(t *testing.T) {
	t.Parallel()

	state, service := newWorld(t)
	state.forbidden = "read"
	_, err := service.StartExport(t.Context(), domain.Actor{})
	require.ErrorIs(t, err, ErrDenied)
	state.forbidden = "write"
	_, err = service.ReviewImport(t.Context(), domain.Actor{}, file(t, `{"Key":"a"}`))
	require.ErrorIs(t, err, ErrDenied)
	state.forbidden, state.stored = "", keepAtMost
	_, err = service.StartExport(t.Context(), domain.Actor{})
	require.ErrorIs(t, err, domain.ErrTooManyTransfers)
}
