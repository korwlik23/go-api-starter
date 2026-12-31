package sections

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	gormdb "gorm.io/gorm"
)

var slugPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,127}$`)

type taxonomy struct {
	Kind string `json:"kind"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func (term taxonomy) key() string { return term.Kind + ":" + term.Slug }

// Taxonomies moves categories and tags. Publishing has no use cases for them
// yet, so this section works on their table itself.
type Taxonomies struct {
	Source
	NewID func() (string, error)
	Now   func() time.Time
}

func (Taxonomies) Name() string            { return "taxonomies" }
func (Taxonomies) ReadPermission() string  { return publishing.PermissionPagesReadOwn }
func (Taxonomies) WritePermission() string { return publishing.PermissionPagesWriteOwn }

func (section Taxonomies) Export(ctx context.Context, actor domain.Actor) ([]json.RawMessage, error) {
	db, account, err := section.account(ctx, actor)
	if err != nil {
		return nil, err
	}
	var terms []taxonomy
	if err := db.Table("taxonomies").Select("kind, slug, name").
		Where("account_id = ? AND deleted_at IS NULL", account).Order("kind, slug").Find(&terms).Error; err != nil {
		return nil, fmt.Errorf("export taxonomies: %w", err)
	}
	return encodeAll(terms)
}

func (section Taxonomies) Compare(ctx context.Context, actor domain.Actor, entry json.RawMessage) (domain.ReportItem, error) {
	term, id, err := section.find(ctx, actor, entry)
	item := domain.ReportItem{Key: term.key(), Outcome: domain.OutcomeCreate}
	if err != nil || id == "" {
		return item, err
	}
	db, _, err := section.account(ctx, actor)
	if err != nil {
		return item, err
	}
	encoded, err := databaseid.Encode(db.Dialector.Name(), id)
	if err != nil {
		return item, err
	}
	var current taxonomy
	if err := db.Table("taxonomies").Select("kind, slug, name").Where("id = ?", encoded).Take(&current).Error; err != nil {
		return item, fmt.Errorf("read taxonomy: %w", err)
	}
	return compared(item, term, current)
}

func (section Taxonomies) Apply(ctx context.Context, actor domain.Actor, entry json.RawMessage) error {
	term, id, err := section.find(ctx, actor, entry)
	if err != nil {
		return err
	}
	db, account, err := section.account(ctx, actor)
	if err != nil {
		return err
	}
	now := section.Now().UTC()
	if id != "" {
		encoded, err := databaseid.Encode(db.Dialector.Name(), id)
		if err != nil {
			return err
		}
		return refusal(db.Table("taxonomies").Where("id = ?", encoded).Updates(map[string]any{
			"name": term.Name, "version": gormdb.Expr("version + ?", 1), "updated_at": now,
		}).Error)
	}
	if id, err = section.NewID(); err != nil {
		return err
	}
	encoded, err := databaseid.Encode(db.Dialector.Name(), id)
	if err != nil {
		return err
	}
	return refusal(db.Table("taxonomies").Create(map[string]any{
		"id": encoded, "account_id": account, "kind": term.Kind, "slug": term.Slug, "name": term.Name,
		"version": int64(1), "created_at": now, "updated_at": now,
	}).Error)
}

func (section Taxonomies) find(ctx context.Context, actor domain.Actor, entry json.RawMessage) (taxonomy, string, error) {
	term, err := decode[taxonomy](entry)
	if err != nil {
		return term, "", err
	}
	name := utf8.RuneCountInString(term.Name)
	if (term.Kind != "category" && term.Kind != "tag") || !slugPattern.MatchString(term.Slug) ||
		name < 1 || name > 128 || strings.TrimSpace(term.Name) != term.Name {
		return taxonomy{}, "", ports.Problem(domain.NoteInvalid)
	}
	id, err := section.findID(ctx, "taxonomies", match{"account_id": actor.AccountID, "kind": term.Kind, "slug": term.Slug})
	return term, id, err
}

// termsOf lists the terms of a content as sorted keys.
func (section Taxonomies) termsOf(ctx context.Context, actor domain.Actor, contentID string) ([]string, error) {
	db, account, err := section.account(ctx, actor)
	if err != nil {
		return nil, err
	}
	content, err := databaseid.Encode(db.Dialector.Name(), contentID)
	if err != nil {
		return nil, err
	}
	var terms []taxonomy
	if err := db.Table("taxonomies").Select("taxonomies.kind, taxonomies.slug").
		Joins("JOIN content_taxonomy_terms links ON links.taxonomy_id = taxonomies.id AND links.account_id = taxonomies.account_id").
		Where("links.account_id = ? AND links.content_id = ? AND taxonomies.deleted_at IS NULL", account, content).
		Find(&terms).Error; err != nil {
		return nil, fmt.Errorf("read content terms: %w", err)
	}
	keys := make([]string, 0, len(terms))
	for _, term := range terms {
		keys = append(keys, term.key())
	}
	slices.Sort(keys)
	return keys, nil
}

// link gives a content exactly these terms.
func (section Taxonomies) link(ctx context.Context, actor domain.Actor, contentID string, keys []string) error {
	db, account, err := section.account(ctx, actor)
	if err != nil {
		return err
	}
	content, err := databaseid.Encode(db.Dialector.Name(), contentID)
	if err != nil {
		return err
	}
	if err := db.Table("content_taxonomy_terms").Where("account_id = ? AND content_id = ?", account, content).Delete(nil).Error; err != nil {
		return fmt.Errorf("replace content terms: %w", err)
	}
	for _, key := range slices.Compact(slices.Sorted(slices.Values(keys))) {
		kind, slug, _ := strings.Cut(key, ":")
		id, err := section.findID(ctx, "taxonomies", match{"account_id": actor.AccountID, "kind": kind, "slug": slug})
		if err != nil {
			return err
		}
		if id == "" {
			return ports.Problem(domain.NoteInvalid)
		}
		term, err := databaseid.Encode(db.Dialector.Name(), id)
		if err != nil {
			return err
		}
		if err := db.Table("content_taxonomy_terms").Create(map[string]any{
			"account_id": account, "content_id": content, "taxonomy_id": term, "created_at": section.Now().UTC(),
		}).Error; err != nil {
			return fmt.Errorf("link content term: %w", err)
		}
	}
	return nil
}

func (section Taxonomies) account(ctx context.Context, actor domain.Actor) (*gormdb.DB, any, error) {
	db, err := section.Connections.Connection(ctx)
	if err != nil {
		return nil, nil, err
	}
	account, err := databaseid.Encode(db.Dialector.Name(), actor.AccountID)
	return db, account, err
}
