package application

import (
	"context"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/search/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
)

// memory is a content store and index that behaves like the real ones.
type memory struct {
	content  map[ports.ContentRef][]domain.Translation
	index    map[string]domain.Document
	writes   int
	searched ports.Search
	audited  []AuditEvent
	inside   bool
	failFor  string
	err      error
}

func newMemory() *memory {
	return &memory{content: map[ports.ContentRef][]domain.Translation{}, index: map[string]domain.Document{}}
}

func (store *memory) WithinTransaction(ctx context.Context, run func(context.Context) error) error {
	store.inside = true
	defer func() { store.inside = false }()
	return run(ctx)
}

func (store *memory) LockTranslations(_ context.Context, ref ports.ContentRef) ([]domain.Translation, error) {
	if !store.inside {
		panic("content must be locked inside a transaction")
	}
	if ref.ContentID == store.failFor {
		return nil, errStore
	}
	return store.content[ref], store.err
}

func (store *memory) Index(_ context.Context, document domain.Document) error {
	store.writes++
	store.index[document.TranslationID] = document
	return store.err
}

func (store *memory) Remove(_ context.Context, ids []string) error {
	for _, id := range ids {
		delete(store.index, id)
	}
	return store.err
}

func (store *memory) Query(_ context.Context, search ports.Search) (ports.Page, error) {
	store.searched = search
	return ports.Page{HasMore: true}, store.err
}

func (store *memory) Stamps(_ context.Context, ref ports.ContentRef) (map[string]domain.Stamp, error) {
	stamps := map[string]domain.Stamp{}
	for id, document := range store.index {
		if document.ContentID == ref.ContentID {
			stamps[id] = document.Stamp
		}
	}
	return stamps, store.err
}

func (store *memory) Outdated(ctx context.Context, limit int) ([]ports.ContentRef, error) {
	if store.err != nil {
		return nil, store.err
	}
	var refs []ports.ContentRef
	for ref, translations := range store.content {
		stamps, _ := store.Stamps(ctx, ref)
		outdated := len(stamps) > len(translations)
		for _, translation := range translations {
			outdated = outdated || stamps[translation.ID] != translation.Stamp()
		}
		if outdated && len(refs) < limit {
			refs = append(refs, ref)
		}
	}
	return refs, nil
}

func (store *memory) Expire(context.Context) error {
	for id, document := range store.index {
		document.Stamp = domain.Stamp{}
		store.index[id] = document
	}
	return store.err
}

func (store *memory) Summary(context.Context) (ports.Summary, error) {
	return ports.Summary{Translations: 3, Indexed: 1}, store.err
}

func (store *memory) RecordSearchEvent(_ context.Context, event AuditEvent) error {
	if !store.inside {
		panic("audit must share the transaction")
	}
	store.audited = append(store.audited, event)
	return nil
}

func fixedNow() time.Time { return time.Unix(100, 0).UTC() }
