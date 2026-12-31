package application

import (
	"context"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/search/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
)

// SyncContent makes the index match one content item as it is now. Running it
// again, late or twice at once gives the same result.
type SyncContent struct {
	source       ports.ContentSource
	index        ports.SearchIndex
	state        ports.IndexState
	transactions database.Transactor
	now          func() time.Time
}

func NewSyncContent(
	source ports.ContentSource, index ports.SearchIndex, state ports.IndexState, transactions database.Transactor, now func() time.Time,
) (*SyncContent, error) {
	if source == nil || index == nil || state == nil || transactions == nil || now == nil {
		return nil, ErrInvalidDependencies
	}
	return &SyncContent{source: source, index: index, state: state, transactions: transactions, now: now}, nil
}

func (sync *SyncContent) Execute(ctx context.Context, ref ports.ContentRef) error {
	return sync.transactions.WithinTransaction(ctx, func(ctx context.Context) error {
		translations, err := sync.source.LockTranslations(ctx, ref)
		if err != nil {
			return err
		}
		indexed, err := sync.state.Stamps(ctx, ref)
		if err != nil {
			return err
		}
		for _, translation := range translations {
			stamp, exists := indexed[translation.ID]
			delete(indexed, translation.ID)
			if exists && stamp == translation.Stamp() {
				continue
			}
			if err := sync.index.Index(ctx, domain.NewDocument(translation, sync.now().UTC())); err != nil {
				return err
			}
		}
		if len(indexed) == 0 {
			return nil
		}
		gone := make([]string, 0, len(indexed))
		for id := range indexed {
			gone = append(gone, id)
		}
		return sync.index.Remove(ctx, gone)
	})
}
