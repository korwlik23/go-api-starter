package application

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/search/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

var errStore = errors.New("store failed")

func translation(id, content string, version int64) domain.Translation {
	return domain.Translation{ID: id, AccountID: "a", ContentID: content, LocaleID: "th", Version: version, Title: "บ้าน"}
}

func newSync(t *testing.T, store *memory) *SyncContent {
	t.Helper()
	sync, err := NewSyncContent(store, store, store, store, fixedNow)
	require.NoError(t, err)
	return sync
}

func TestSyncFollowsTheCurrentContent(t *testing.T) {
	t.Parallel()
	store, ctx, ref := newMemory(), context.Background(), ports.ContentRef{AccountID: "a", ContentID: "c"}
	sync := newSync(t, store)

	store.content[ref] = []domain.Translation{translation("t1", "c", 1), translation("t2", "c", 1)}
	require.NoError(t, sync.Execute(ctx, ref))
	require.Len(t, store.index, 2)
	require.Equal(t, fixedNow(), store.index["t1"].IndexedAt)

	require.NoError(t, sync.Execute(ctx, ref))
	require.Equal(t, 2, store.writes, "unchanged content is not written again")

	store.content[ref] = []domain.Translation{translation("t1", "c", 2)}
	require.NoError(t, sync.Execute(ctx, ref))
	require.Len(t, store.index, 1)
	require.Equal(t, int64(2), store.index["t1"].Stamp.Version)
}

func TestContentEventsUpdateTheIndex(t *testing.T) {
	t.Parallel()
	store, ref := newMemory(), ports.ContentRef{AccountID: "a", ContentID: "c"}
	store.content[ref] = []domain.Translation{translation("t1", "c", 1)}
	follow, err := NewFollowEvents(newSync(t, store))
	require.NoError(t, err)

	for name, want := range map[string]bool{
		events.ContentPublished: true, events.ContentUnpublished: true, events.ContentDeleted: true, events.MediaFinalized: false,
	} {
		require.Equal(t, want, follow.Handles(name), name)
	}
	require.NoError(t, follow.Handle(context.Background(), events.Event{Name: events.ContentPublished, AccountID: "a", SubjectID: "c"}))
	require.Contains(t, store.index, "t1")
}

func TestCatchUpIndexesEverythingInBatches(t *testing.T) {
	t.Parallel()
	store := newMemory()
	for index := range outdatedPerBatch*2 + 5 {
		id := fmt.Sprint(index)
		store.content[ports.ContentRef{AccountID: "a", ContentID: id}] = []domain.Translation{translation("t"+id, id, 1)}
	}
	now := fixedNow()
	job, err := NewCatchUp(newSync(t, store), store, func() time.Time { return now })
	require.NoError(t, err)
	require.NoError(t, job.Run(context.Background()))
	require.Len(t, store.index, len(store.content))

	// With nothing left to do, the next comparison waits a moment.
	late := ports.ContentRef{AccountID: "a", ContentID: "late"}
	store.content[late] = []domain.Translation{translation("late", "late", 1)}
	require.NoError(t, job.Run(context.Background()))
	require.NotContains(t, store.index, "late")
	now = now.Add(idlePause)
	require.NoError(t, job.Run(context.Background()))
	require.Contains(t, store.index, "late")
}

func TestCatchUpContinuesPastContentThatFails(t *testing.T) {
	t.Parallel()
	store := newMemory()
	store.failFor = "bad"
	for _, id := range []string{"bad", "good"} {
		store.content[ports.ContentRef{AccountID: "a", ContentID: id}] = []domain.Translation{translation("t-"+id, id, 1)}
	}
	job, err := NewCatchUp(newSync(t, store), store, fixedNow)
	require.NoError(t, err)
	require.ErrorIs(t, job.Run(context.Background()), errStore)
	require.Contains(t, store.index, "t-good")

	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	require.NoError(t, job.Run(stopped))
}
