package gorm

import (
	"context"
	"fmt"

	"github.com/korwlik23/go-api-starter/internal/modules/search/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	"gorm.io/gorm/clause"
)

// ContentSource reads the tables of the publishing module, which search depends on.
type ContentSource struct{ connections database.ConnectionProvider }

type translationRecord struct {
	ID       databaseid.ID `gorm:"column:id"`
	LocaleID databaseid.ID `gorm:"column:locale_id"`
	Version  int64         `gorm:"column:version"`
	Title    string        `gorm:"column:title"`
	Excerpt  *string       `gorm:"column:excerpt"`
	Blocks   []byte        `gorm:"column:blocks"`
	Question *string       `gorm:"column:aeo_question"`
	Answer   *string       `gorm:"column:aeo_answer"`
}

func NewContentSource(connections database.ConnectionProvider) (*ContentSource, error) {
	if connections == nil {
		return nil, ErrInvalidRepository
	}
	return &ContentSource{connections: connections}, nil
}

func (source *ContentSource) LockTranslations(ctx context.Context, ref ports.ContentRef) ([]domain.Translation, error) {
	db, err := source.connections.Connection(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := encodeIDs(db.Dialector.Name(), ref.AccountID, ref.ContentID)
	if err != nil {
		return nil, err
	}
	// The lock comes first: what is read afterwards is at least as new.
	var locked []struct {
		ID databaseid.ID `gorm:"column:id"`
	}
	if err := db.Table("content_items").Select("id").Where("account_id = ? AND id = ? AND deleted_at IS NULL", ids...).
		Clauses(clause.Locking{Strength: "UPDATE"}).Find(&locked).Error; err != nil {
		return nil, fmt.Errorf("lock content for search: %w", err)
	}
	if len(locked) == 0 {
		return nil, nil
	}
	var records []translationRecord
	if err := db.Table("content_translations").
		Select("id, locale_id, version, title, excerpt, blocks, aeo_question, aeo_answer").
		Where("account_id = ? AND content_id = ? AND deleted_at IS NULL", ids...).Find(&records).Error; err != nil {
		return nil, fmt.Errorf("read content for search: %w", err)
	}
	translations := make([]domain.Translation, 0, len(records))
	for _, record := range records {
		translations = append(translations, domain.Translation{
			ID: record.ID.String(), AccountID: ref.AccountID, ContentID: ref.ContentID, LocaleID: record.LocaleID.String(),
			Version: record.Version, Title: record.Title, Excerpt: text(record.Excerpt), Blocks: record.Blocks,
			Question: text(record.Question), Answer: text(record.Answer),
		})
	}
	return translations, nil
}

func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

var _ ports.ContentSource = (*ContentSource)(nil)
