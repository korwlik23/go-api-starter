// Package gorm keeps the search index in the application's own SQL database.
package gorm

import (
	"errors"

	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
)

const (
	documentTable = "search_documents"
	gramTable     = "search_grams"

	itemJoin = "JOIN content_items ON content_items.id = content_translations.content_id AND content_items.account_id = content_translations.account_id"
	existing = "content_items.deleted_at IS NULL AND content_translations.deleted_at IS NULL"
)

var (
	ErrInvalidRepository = errors.New("search: invalid repository")
	errInvalidID         = errors.New("search: invalid id")
)

func encodeIDs(dialect string, ids ...string) ([]any, error) {
	encoded := make([]any, 0, len(ids))
	for _, id := range ids {
		value, err := databaseid.Encode(dialect, id)
		if err != nil {
			return nil, errInvalidID
		}
		encoded = append(encoded, value)
	}
	return encoded, nil
}
