package revisions

import (
	"context"
	"errors"
	"strings"
	"time"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
)

// The recording methods run inside the transaction of a content change, whose
// audit entry covers them.

// RecordSaved keeps the text that a change has just stored.
func (service *Service) RecordSaved(
	ctx context.Context,
	saved ports.ContentDetail,
	actorUserID, changeSummary string,
) error {
	if service == nil || ctx == nil {
		return ErrInvalidRevisionService
	}
	_, err := service.record(ctx, saved, actorUserID, changeSummary, service.dependencies.Now().UTC())
	return err
}

// RecordBefore keeps the text that a change is about to replace, for content
// that was stored before its history was kept.
func (service *Service) RecordBefore(
	ctx context.Context,
	accountID, contentID, translationID, localeID, actorUserID string,
) error {
	if service == nil || ctx == nil {
		return ErrInvalidRevisionService
	}
	page, err := service.dependencies.Repository.List(ctx, ports.RevisionListQuery{
		AccountID: accountID, ContentID: contentID, TranslationID: translationID, Limit: 1,
	})
	if err != nil || len(page.Items) > 0 {
		return err
	}
	current, err := service.dependencies.Content.Get(ctx, accountID, contentID, localeID)
	if err != nil {
		return err
	}
	_, err = service.record(ctx, current, actorUserID, "", current.UpdatedAt)
	if errors.Is(err, ErrInvalidRevisionSnapshot) {
		// Broken content must stay repairable.
		return nil
	}
	return err
}

func (service *Service) record(
	ctx context.Context,
	detail ports.ContentDetail,
	actorUserID, changeSummary string,
	createdAt time.Time,
) (ports.RevisionView, error) {
	raw, hash, err := encodeSnapshot(SnapshotFromContent(detail))
	if err != nil {
		return ports.RevisionView{}, err
	}
	revisionID, err := service.dependencies.NewID()
	if err != nil {
		return ports.RevisionView{}, err
	}
	revision, err := publishingdomain.NewRevision(publishingdomain.RevisionInput{
		ID: revisionID, ContentID: detail.ContentID, TranslationID: detail.TranslationID,
		AuthorID: actorUserID, SnapshotHash: hash, ChangeSummary: strings.TrimSpace(changeSummary),
		SourceVersion: detail.TranslationVersion, CreatedAt: createdAt,
	})
	if err != nil {
		return ports.RevisionView{}, ErrInvalidRevisionService
	}
	if err := service.dependencies.Repository.Create(ctx, ports.CreateRevisionCommand{
		AccountID: detail.AccountID, Revision: revision, Snapshot: raw,
	}); err != nil {
		return ports.RevisionView{}, err
	}
	return ports.RevisionView{AccountID: detail.AccountID, Revision: revision, Snapshot: raw}, nil
}
