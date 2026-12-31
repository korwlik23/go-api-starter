package gorm

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/search/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
)

type hitRecord struct {
	ContentID     databaseid.ID `gorm:"column:content_id"`
	TranslationID databaseid.ID `gorm:"column:translation_id"`
	Kind          string        `gorm:"column:kind"`
	Status        string        `gorm:"column:status"`
	Slug          string        `gorm:"column:slug"`
	Path          string        `gorm:"column:path"`
	Title         string        `gorm:"column:title"`
	Summary       string        `gorm:"column:summary"`
	UpdatedAt     time.Time     `gorm:"column:updated_at"`
}

const hitColumns = "content_translations.content_id, content_translations.id AS translation_id, content_items.kind, " +
	"content_translations.status, content_translations.slug, content_translations.path, content_translations.title, " +
	"search_documents.summary, content_translations.updated_at"

// Query checks existence and status on the content itself, never on the index:
// an entry that is behind cannot show content that was taken down.
func (index *Index) Query(ctx context.Context, search ports.Search) (ports.Page, error) {
	db, err := index.connections.Connection(ctx)
	if err != nil {
		return ports.Page{}, err
	}
	ids, err := encodeIDs(db.Dialector.Name(), search.AccountID, search.LocaleID)
	if err != nil {
		return ports.Page{}, domain.ErrInvalidQuery
	}
	account, locale := ids[0], ids[1]
	score, scoreValues := relevance(search.Query)
	matching := db.Table(gramTable).Select("translation_id").
		Where("account_id = ? AND locale_id = ? AND gram IN ?", account, locale, search.Query.Grams).
		Group("translation_id").Having("COUNT(*) = ?", len(search.Query.Grams))
	query := db.Table(documentTable).Select(hitColumns+", "+score+" AS score", scoreValues...).
		Joins("JOIN content_translations ON content_translations.id = search_documents.translation_id").Joins(itemJoin).
		Where("search_documents.account_id = ? AND search_documents.locale_id = ?", account, locale).
		Where(existing).
		Where("search_documents.translation_id IN (?)", matching)
	if search.PublishedOnly {
		query = query.Where("content_items.status = 'published' AND content_translations.status = 'published'")
	}
	for _, term := range search.Query.Terms {
		query = query.Where("(search_documents.title_text LIKE ? OR search_documents.body_text LIKE ?)", contains(term), contains(term))
	}
	var records []hitRecord
	if err := query.Order("score DESC, content_translations.updated_at DESC, content_translations.id").
		Limit(search.Limit + 1).Offset(search.Offset).Find(&records).Error; err != nil {
		return ports.Page{}, fmt.Errorf("search content: %w", err)
	}
	page := ports.Page{HasMore: len(records) > search.Limit}
	for _, record := range records[:min(len(records), search.Limit)] {
		page.Items = append(page.Items, ports.Hit{
			ContentID: record.ContentID.String(), TranslationID: record.TranslationID.String(), Kind: record.Kind, Status: record.Status,
			Slug: record.Slug, Path: record.Path, Title: record.Title, Summary: record.Summary, UpdatedAt: record.UpdatedAt.UTC(),
		})
	}
	return page, nil
}

// relevance puts matches in the title first, and titles that start with the
// whole phrase before those.
func relevance(query domain.Query) (string, []any) {
	parts := []string{"CASE WHEN search_documents.title_text LIKE ? THEN 1 ELSE 0 END"}
	values := []any{query.Phrase + "%"}
	for _, term := range query.Terms {
		parts = append(parts, "CASE WHEN search_documents.title_text LIKE ? THEN 2 ELSE 0 END")
		values = append(values, contains(term))
	}
	return "(" + strings.Join(parts, " + ") + ")", values
}

// contains needs no escaping: normalized terms hold letters, marks and digits only.
func contains(term string) string { return "%" + term + "%" }
