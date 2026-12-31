package sections

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing"
	contentapp "github.com/korwlik23/go-api-starter/internal/modules/publishing/application/content"
	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	publishingports "github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
)

// contentEntry is one language of one content.
type contentEntry struct {
	Kind       publishingdomain.Kind    `json:"kind"`
	ContentKey string                   `json:"content_key"`
	Locale     string                   `json:"locale"`
	Slug       string                   `json:"slug"`
	Path       string                   `json:"path"`
	Title      string                   `json:"title"`
	Excerpt    string                   `json:"excerpt"`
	Blocks     []publishingdomain.Block `json:"blocks"`
	SEO        contentSEO               `json:"seo"`
	GEO        contentGEO               `json:"geo"`
	AEO        contentAEO               `json:"aeo"`
	Taxonomies []string                 `json:"taxonomies"`
	// Status tells a reader of the file what was public. An import ignores it
	// and always writes a draft.
	Status string `json:"status,omitempty"`
}

type contentSEO struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type contentGEO struct {
	Region   string `json:"region"`
	Locality string `json:"locality"`
}

type contentAEO struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// Content moves pages and posts, one entry per language.
type Content struct {
	Source
	Repository publishingports.ContentRepository
	Mutations  *contentapp.ContentMutations
	Terms      Taxonomies
}

func (Content) Name() string            { return "content" }
func (Content) ReadPermission() string  { return publishing.PermissionPagesReadOwn }
func (Content) WritePermission() string { return publishing.PermissionPagesWriteOwn }

func (section Content) Export(ctx context.Context, actor domain.Actor) ([]json.RawMessage, error) {
	locales, err := section.Locales.ListEnabled(ctx)
	if err != nil {
		return nil, err
	}
	entries := []contentEntry{}
	for _, locale := range locales {
		query := publishingports.ContentListQuery{AccountID: actor.AccountID, LocaleID: locale.ID, Limit: pageSize}
		for {
			page, err := section.Repository.List(ctx, query)
			if err != nil {
				return nil, err
			}
			for _, item := range page.Items {
				detail, err := section.Repository.Get(ctx, actor.AccountID, item.ContentID, locale.ID)
				if errors.Is(err, publishingports.ErrContentNotFound) {
					continue
				}
				if err != nil {
					return nil, err
				}
				entry, err := section.entry(ctx, actor, detail, locale.Tag)
				if err != nil {
					return nil, err
				}
				entry.Status = string(detail.TranslationStatus)
				entries = append(entries, entry)
			}
			if page.Next == nil {
				break
			}
			query.After = page.Next
		}
	}
	return encodeAll(entries)
}

func (section Content) Compare(ctx context.Context, actor domain.Actor, raw json.RawMessage) (domain.ReportItem, error) {
	entry, err := decode[contentEntry](raw)
	item := domain.ReportItem{Key: entry.ContentKey + " (" + entry.Locale + ")", Outcome: domain.OutcomeCreate}
	if err != nil {
		return domain.ReportItem{}, err
	}
	if err := contentapp.Validate(contentapp.ContentValidationInput{
		Locale: entry.Locale, Slug: entry.Slug, Path: entry.Path, Title: entry.Title, Excerpt: entry.Excerpt,
		Blocks: entry.Blocks, SEO: entry.seo(), GEO: publishingdomain.GEOFields(entry.GEO), AEO: publishingdomain.AEOFields(entry.AEO),
	}); err != nil {
		return item, ports.Problem(domain.NoteInvalid)
	}
	if item.Note, err = section.imageNote(ctx, actor, entry.Blocks); err != nil {
		return item, err
	}
	_, current, err := section.find(ctx, actor, entry)
	if err != nil || current == nil {
		return item, err
	}
	existing, err := section.entry(ctx, actor, *current, entry.Locale)
	if err != nil {
		return item, err
	}
	if current.TranslationStatus == publishingdomain.StatusPublished {
		item.Note = domain.NoteGoesOffline
	}
	entry.Status = ""
	entry.Taxonomies = sortedTerms(entry.Taxonomies)
	return compared(item, entry, existing)
}

func (section Content) Apply(ctx context.Context, actor domain.Actor, raw json.RawMessage) error {
	entry, err := decode[contentEntry](raw)
	if err != nil {
		return err
	}
	contentID, current, err := section.find(ctx, actor, entry)
	if err != nil {
		return err
	}
	if current == nil {
		created, err := section.Mutations.Create(ctx, contentapp.CreateInput{
			ContentID: contentID, AccountID: actor.AccountID, ActorUserID: actor.UserID, RequestID: actor.RequestID,
			Kind: entry.Kind, ContentKey: entry.ContentKey, Locale: entry.Locale, Slug: entry.Slug, Path: entry.Path,
			Title: entry.Title, Excerpt: entry.Excerpt, Blocks: entry.Blocks, SEO: entry.seo(),
			GEO: publishingdomain.GEOFields(entry.GEO), AEO: publishingdomain.AEOFields(entry.AEO), ChangeSummary: changeSummary,
		})
		if err != nil {
			return contentRefusal(err)
		}
		contentID = created.ContentID
	} else if _, err := section.Mutations.Update(ctx, contentapp.UpdateInput{
		AccountID: actor.AccountID, ActorUserID: actor.UserID, RequestID: actor.RequestID,
		ContentID: contentID, TranslationID: current.TranslationID, ExpectedVersion: current.TranslationVersion,
		Locale: entry.Locale, Slug: entry.Slug, Path: entry.Path, Title: entry.Title, Excerpt: entry.Excerpt,
		Blocks: entry.Blocks, SEO: entry.seo(), GEO: publishingdomain.GEOFields(entry.GEO), AEO: publishingdomain.AEOFields(entry.AEO),
		ChangeSummary: changeSummary,
	}); err != nil {
		return contentRefusal(err)
	}
	return section.Terms.link(ctx, actor, contentID, entry.Taxonomies)
}

// find answers the content of the key, and its text when the language exists.
func (section Content) find(ctx context.Context, actor domain.Actor, entry contentEntry) (string, *publishingports.ContentDetail, error) {
	localeID, err := section.localeID(ctx, entry.Locale)
	if err != nil {
		return "", nil, err
	}
	contentID, err := section.findID(ctx, "content_items", match{"account_id": actor.AccountID, "content_key": entry.ContentKey})
	if err != nil || contentID == "" {
		return "", nil, err
	}
	sameKind, err := section.findID(ctx, "content_items", match{"id": contentID, "kind": string(entry.Kind)})
	if err != nil {
		return "", nil, err
	}
	if sameKind == "" {
		return "", nil, ports.Problem(domain.NoteKindDiffers)
	}
	current, err := section.Repository.Get(ctx, actor.AccountID, contentID, localeID)
	if errors.Is(err, publishingports.ErrContentNotFound) {
		return contentID, nil, nil
	}
	return contentID, &current, err
}

func (section Content) entry(ctx context.Context, actor domain.Actor, detail publishingports.ContentDetail, locale string) (contentEntry, error) {
	terms, err := section.Terms.termsOf(ctx, actor, detail.ContentID)
	return contentEntry{
		Kind: detail.Kind, ContentKey: detail.ContentKey, Locale: locale, Slug: detail.Slug, Path: detail.Path,
		Title: detail.Title, Excerpt: detail.Excerpt, Blocks: detail.Blocks,
		SEO: contentSEO{Title: detail.SEO.Title, Description: detail.SEO.Description},
		GEO: contentGEO(detail.GEO), AEO: contentAEO(detail.AEO), Taxonomies: terms,
	}, err
}

// imageNote warns about images whose files are not in this installation.
func (section Content) imageNote(ctx context.Context, actor domain.Actor, blocks []publishingdomain.Block) (string, error) {
	for _, block := range blocks {
		id, isText := block.Data["asset_id"].(string)
		if block.Type != publishingdomain.BlockImage || !isText {
			continue
		}
		found, err := section.findID(ctx, "media_assets", match{"account_id": actor.AccountID, "id": id})
		var problem ports.Problem
		if err != nil && !errors.As(err, &problem) {
			return "", err
		}
		if found == "" {
			return domain.NoteImagesMissing, nil
		}
	}
	return "", nil
}

func (entry contentEntry) seo() publishingdomain.SEOFields {
	return publishingdomain.SEOFields{Title: entry.SEO.Title, Description: entry.SEO.Description}
}

func sortedTerms(terms []string) []string {
	sorted := append([]string{}, terms...)
	slices.Sort(sorted)
	return slices.Compact(sorted)
}

func contentRefusal(err error) error {
	if errors.Is(err, publishingports.ErrContentAddressTaken) {
		return ports.Problem(domain.NoteAddressTaken)
	}
	if errors.Is(err, publishingports.ErrContentConflict) {
		return ports.Problem(domain.NoteChangedMeanwhile)
	}
	return refusal(err, contentapp.ErrInvalidContent, contentapp.ErrInvalidContentMutation)
}
