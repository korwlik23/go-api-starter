package gorm

import (
	"context"
	"fmt"

	"github.com/korwlik23/go-api-starter/internal/modules/search/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
)

const gramsPerInsert = 500

type Index struct{ connections database.ConnectionProvider }

func NewIndex(connections database.ConnectionProvider) (*Index, error) {
	if connections == nil {
		return nil, ErrInvalidRepository
	}
	return &Index{connections: connections}, nil
}

// Index replaces the entry of one translation. The caller holds the transaction.
func (index *Index) Index(ctx context.Context, document domain.Document) error {
	if err := index.Remove(ctx, []string{document.TranslationID}); err != nil {
		return err
	}
	db, err := index.connections.Connection(ctx)
	if err != nil {
		return err
	}
	ids, err := encodeIDs(db.Dialector.Name(), document.TranslationID, document.AccountID, document.ContentID, document.LocaleID)
	if err != nil {
		return err
	}
	translation, account, content, locale := ids[0], ids[1], ids[2], ids[3]
	if err := db.Table(documentTable).Create(map[string]any{
		"translation_id": translation, "account_id": account, "content_id": content, "locale_id": locale,
		"translation_version": document.Stamp.Version, "index_format": document.Stamp.Format,
		"title_text": document.TitleText, "body_text": document.BodyText, "summary": document.Summary, "indexed_at": document.IndexedAt,
	}).Error; err != nil {
		return fmt.Errorf("store search document: %w", err)
	}
	rows := make([]map[string]any, 0, len(document.Grams))
	for _, gram := range document.Grams {
		rows = append(rows, map[string]any{"account_id": account, "locale_id": locale, "gram": gram, "translation_id": translation})
	}
	for start := 0; start < len(rows); start += gramsPerInsert {
		if err := db.Table(gramTable).Create(rows[start:min(start+gramsPerInsert, len(rows))]).Error; err != nil {
			return fmt.Errorf("store search grams: %w", err)
		}
	}
	return nil
}

func (index *Index) Remove(ctx context.Context, translationIDs []string) error {
	db, err := index.connections.Connection(ctx)
	if err != nil {
		return err
	}
	ids, err := encodeIDs(db.Dialector.Name(), translationIDs...)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	if err := db.Exec("DELETE FROM "+documentTable+" WHERE translation_id IN ?", ids).Error; err != nil {
		return fmt.Errorf("remove search documents: %w", err)
	}
	return nil
}

var _ ports.SearchIndex = (*Index)(nil)
