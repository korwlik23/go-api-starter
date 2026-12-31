package revisions

import (
	"context"
	"testing"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
	"github.com/stretchr/testify/require"
)

func recordingService(t *testing.T, repository *revisionRepositoryFake, current ports.ContentDetail) *Service {
	t.Helper()

	service, err := NewService(RevisionDependencies{
		Repository: repository, Content: &revisionContentRepositoryFake{detail: current},
		NewID: sequenceRevisionID, Now: fixedRevisionNow,
	})
	require.NoError(t, err)
	return service
}

func TestRecordSavedKeepsTheTextAndItsReason(t *testing.T) {
	t.Parallel()

	repository := &revisionRepositoryFake{}
	service := recordingService(t, repository, ports.ContentDetail{})
	require.NoError(t, service.RecordSaved(t.Context(), revisionDetail(4), revisionLocaleID, "Fix a typo"))

	require.Equal(t, int64(4), repository.created.Revision.SourceVersion)
	require.Equal(t, "Fix a typo", repository.created.Revision.ChangeSummary)
	snapshot, err := decodeSnapshot(repository.created.Snapshot, repository.created.Revision.SnapshotHash)
	require.NoError(t, err)
	require.Equal(t, "Home", snapshot.Title)
}

func TestRecordBeforeKeepsContentThatHasNoHistoryYet(t *testing.T) {
	t.Parallel()

	repository := &revisionRepositoryFake{}
	service := recordingService(t, repository, revisionDetail(3))
	require.NoError(t, service.RecordBefore(t.Context(), revisionAccountID, revisionContentID, revisionTranslationID, revisionLocaleID, revisionLocaleID))
	require.Equal(t, int64(3), repository.created.Revision.SourceVersion)

	repository.listed = []ports.RevisionView{{}}
	repository.created = ports.CreateRevisionCommand{}
	require.NoError(t, service.RecordBefore(t.Context(), revisionAccountID, revisionContentID, revisionTranslationID, revisionLocaleID, revisionLocaleID))
	require.Empty(t, repository.created.Revision.ID, "history exists already")
}

func TestRecordBeforeDoesNotStopTheRepairOfBrokenContent(t *testing.T) {
	t.Parallel()

	broken := revisionDetail(1)
	broken.Blocks = nil
	repository := &revisionRepositoryFake{}
	service := recordingService(t, repository, broken)
	require.NoError(t, service.RecordBefore(t.Context(), revisionAccountID, revisionContentID, revisionTranslationID, revisionLocaleID, revisionLocaleID))
	require.Empty(t, repository.created.Revision.ID)
}

func TestRollbackToAPublishedRevisionGivesADraft(t *testing.T) {
	t.Parallel()

	published := validRevisionSnapshot()
	published.Status = publishingdomain.StatusPublished
	raw, hash, err := encodeSnapshot(published)
	require.NoError(t, err)
	repository := &revisionRepositoryFake{views: map[string]ports.RevisionView{"source": {
		Revision: publishingdomain.Revision{ID: "source", ContentID: revisionContentID, TranslationID: revisionTranslationID, SnapshotHash: hash, SourceVersion: 1, CreatedAt: fixedRevisionNow()},
		Snapshot: raw,
	}}}
	service := recordingService(t, repository, revisionDetail(2))
	_, err = service.Rollback(context.Background(), RollbackInput{
		AccountID: revisionAccountID, ActorUserID: revisionLocaleID, RequestID: "rollback",
		ContentID: revisionContentID, TranslationID: revisionTranslationID, LocaleID: revisionLocaleID,
		RevisionID: "source", ExpectedVersion: 2,
	})
	require.NoError(t, err)
	require.Equal(t, publishingdomain.StatusDraft, repository.restored.TranslationStatus, "publishing needs its own permission")
	require.Equal(t, publishingdomain.StatusDraft, repository.restored.ContentStatus)
}
