package gorm

import (
	"context"
	"fmt"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/search/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	gormdb "gorm.io/gorm"
)

const (
	documentJoin = "LEFT JOIN search_documents ON search_documents.translation_id = content_translations.id"
	current      = "search_documents.translation_version = content_translations.version AND search_documents.index_format = ?"
)

func (index *Index) Stamps(ctx context.Context, ref ports.ContentRef) (map[string]domain.Stamp, error) {
	db, err := index.connections.Connection(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := encodeIDs(db.Dialector.Name(), ref.AccountID, ref.ContentID)
	if err != nil {
		return nil, err
	}
	var records []struct {
		TranslationID databaseid.ID `gorm:"column:translation_id"`
		Version       int64         `gorm:"column:translation_version"`
		Format        int           `gorm:"column:index_format"`
	}
	if err := db.Table(documentTable).Select("translation_id, translation_version, index_format").
		Where("account_id = ? AND content_id = ?", ids...).Find(&records).Error; err != nil {
		return nil, fmt.Errorf("read search stamps: %w", err)
	}
	stamps := make(map[string]domain.Stamp, len(records))
	for _, record := range records {
		stamps[record.TranslationID.String()] = domain.Stamp{Version: record.Version, Format: record.Format}
	}
	return stamps, nil
}

func (index *Index) Outdated(ctx context.Context, limit int) ([]ports.ContentRef, error) {
	db, err := index.connections.Connection(ctx)
	if err != nil {
		return nil, err
	}
	refs, err := contentRefs(contentWithIndex(db).Where(existing).
		Where("(search_documents.translation_id IS NULL OR NOT ("+current+"))", domain.IndexFormat), limit)
	if err != nil || len(refs) == limit {
		return refs, err
	}
	gone, err := contentRefs(contentWithIndex(db).Where("search_documents.translation_id IS NOT NULL").
		Where("NOT ("+existing+")"), limit-len(refs))
	return append(refs, gone...), err
}

func (index *Index) Expire(ctx context.Context) error {
	db, err := index.connections.Connection(ctx)
	if err != nil {
		return err
	}
	if err := db.Exec("UPDATE " + documentTable + " SET translation_version = 0 WHERE translation_version <> 0").Error; err != nil {
		return fmt.Errorf("expire search index: %w", err)
	}
	return nil
}

func (index *Index) Summary(ctx context.Context) (ports.Summary, error) {
	db, err := index.connections.Connection(ctx)
	if err != nil {
		return ports.Summary{}, err
	}
	var record struct {
		Translations int64      `gorm:"column:translations"`
		Indexed      int64      `gorm:"column:indexed"`
		LastIndexed  *time.Time `gorm:"column:last_indexed"`
	}
	if err := contentWithIndex(db).Where(existing).
		Select("COUNT(*) AS translations, COUNT(CASE WHEN "+current+" THEN 1 END) AS indexed, MAX(search_documents.indexed_at) AS last_indexed", domain.IndexFormat).
		Scan(&record).Error; err != nil {
		return ports.Summary{}, fmt.Errorf("summarize search index: %w", err)
	}
	return ports.Summary{Translations: record.Translations, Indexed: record.Indexed, LastIndexed: record.LastIndexed}, nil
}

func contentWithIndex(db *gormdb.DB) *gormdb.DB {
	return db.Table("content_translations").Joins(itemJoin).Joins(documentJoin)
}

func contentRefs(query *gormdb.DB, limit int) ([]ports.ContentRef, error) {
	var records []struct {
		AccountID databaseid.ID `gorm:"column:account_id"`
		ContentID databaseid.ID `gorm:"column:content_id"`
	}
	if err := query.Distinct("content_translations.account_id, content_translations.content_id").Limit(limit).Find(&records).Error; err != nil {
		return nil, fmt.Errorf("find outdated search entries: %w", err)
	}
	refs := make([]ports.ContentRef, 0, len(records))
	for _, record := range records {
		refs = append(refs, ports.ContentRef{AccountID: record.AccountID.String(), ContentID: record.ContentID.String()})
	}
	return refs, nil
}

var _ ports.IndexState = (*Index)(nil)
