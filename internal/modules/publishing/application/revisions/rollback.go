package revisions

import (
	"context"
	"strings"

	publishingapplication "github.com/korwlik23/go-api-starter/internal/modules/publishing/application"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
)

// Rollback brings back the text of a revision as a draft. Making it public again
// needs the publish permission, like any other edit.
func (service *Service) Rollback(
	ctx context.Context,
	input RollbackInput,
) (result RollbackResult, resultErr error) {
	if service == nil || ctx == nil ||
		strings.TrimSpace(input.AccountID) == "" ||
		strings.TrimSpace(input.ActorUserID) == "" ||
		strings.TrimSpace(input.RequestID) == "" ||
		strings.TrimSpace(input.ContentID) == "" ||
		strings.TrimSpace(input.TranslationID) == "" ||
		strings.TrimSpace(input.LocaleID) == "" ||
		strings.TrimSpace(input.RevisionID) == "" ||
		input.ExpectedVersion < 1 {
		return RollbackResult{}, ErrInvalidRevisionService
	}
	now := service.dependencies.Now().UTC()
	if now.IsZero() {
		return RollbackResult{}, ErrInvalidRevisionService
	}
	source, err := service.dependencies.Repository.Get(
		ctx, input.AccountID, input.ContentID, input.RevisionID,
	)
	if err != nil {
		return RollbackResult{}, err
	}
	if source.Revision.TranslationID != input.TranslationID {
		return RollbackResult{}, ports.ErrRevisionNotFound
	}
	snapshot, err := decodeSnapshot(source.Snapshot, source.Revision.SnapshotHash)
	if err != nil {
		return RollbackResult{}, err
	}
	current, err := service.dependencies.Content.Get(
		ctx, input.AccountID, input.ContentID, input.LocaleID,
	)
	if err != nil {
		return RollbackResult{}, err
	}
	detail := snapshotDetail(snapshot, current, now)
	if detail.TranslationVersion != input.ExpectedVersion+1 {
		return RollbackResult{}, ports.ErrRevisionConflict
	}
	operation := func(operationContext context.Context) error {
		restored, restoreErr := service.dependencies.Repository.RestoreContent(
			operationContext,
			ports.RestoreContentCommand{
				AccountID: input.AccountID, ContentID: input.ContentID,
				TranslationID: input.TranslationID, ExpectedVersion: input.ExpectedVersion,
				Detail: detail, UpdatedAt: now,
			},
		)
		if restoreErr != nil {
			return restoreErr
		}
		result.Content = restored
		revision, err := service.record(operationContext, restored, input.ActorUserID, input.ChangeSummary, now)
		if err != nil {
			return err
		}
		if err := publishingapplication.PublishStatusChange(
			operationContext, service.dependencies.Events, publishingapplication.StatusChange{
				AccountID: input.AccountID, ContentID: input.ContentID,
				TranslationID: input.TranslationID, LocaleID: detail.LocaleID,
				From: current.TranslationStatus, To: detail.TranslationStatus,
			},
		); err != nil {
			return err
		}
		if service.dependencies.Auditor != nil {
			if err := service.dependencies.Auditor.RecordRevisionChange(
				operationContext,
				RevisionAuditEvent{
					ActorUserID: input.ActorUserID, AccountID: input.AccountID,
					RequestID: input.RequestID, Action: "publishing.revision.rolled_back",
					ContentID: input.ContentID, TranslationID: input.TranslationID,
					RevisionID: revision.Revision.ID, Version: revision.Revision.SourceVersion,
					Data: map[string]any{"source_revision_id": source.Revision.ID, "source_version": source.Revision.SourceVersion},
				},
			); err != nil {
				return err
			}
		}
		result.Revision = revision
		return nil
	}
	resultErr = service.runMutation(ctx, operation)
	return result, resultErr
}
