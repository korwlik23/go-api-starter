// Package ports defines what search needs from its index and from the content it
// covers. Another search engine replaces the index by implementing SearchIndex.
package ports

import (
	"context"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/search/domain"
)

// ContentRef names one content item with all its translations.
type ContentRef struct{ AccountID, ContentID string }

// ContentSource reads the content that belongs in the index.
type ContentSource interface {
	// LockTranslations returns the translations that exist now. It holds the
	// content until the transaction ends, so an older state cannot be indexed
	// over a newer one.
	LockTranslations(context.Context, ContentRef) ([]domain.Translation, error)
}

type SearchIndex interface {
	Index(context.Context, domain.Document) error
	Remove(ctx context.Context, translationIDs []string) error
	Query(context.Context, Search) (Page, error)
}

// IndexState compares the index with the content.
type IndexState interface {
	Stamps(context.Context, ContentRef) (map[string]domain.Stamp, error)
	// Outdated lists content that is missing, changed or gone.
	Outdated(ctx context.Context, limit int) ([]ContentRef, error)
	// Expire makes everything outdated. The old entries stay searchable until
	// they are replaced.
	Expire(context.Context) error
	Summary(context.Context) (Summary, error)
}

type Summary struct {
	Translations int64
	Indexed      int64
	LastIndexed  *time.Time
}

type Search struct {
	AccountID     string
	LocaleID      string
	Query         domain.Query
	PublishedOnly bool
	Limit         int
	Offset        int
}

type Page struct {
	Items   []Hit
	HasMore bool
}

type Hit struct {
	ContentID     string
	TranslationID string
	Kind          string
	Status        string
	Slug          string
	Path          string
	Title         string
	Summary       string
	UpdatedAt     time.Time
}
