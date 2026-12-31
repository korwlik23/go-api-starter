package sections

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/korwlik23/go-api-starter/internal/modules/discoverability"
	seoapp "github.com/korwlik23/go-api-starter/internal/modules/discoverability/application/settings"
	discoverabilitydomain "github.com/korwlik23/go-api-starter/internal/modules/discoverability/domain"
	discoverabilityports "github.com/korwlik23/go-api-starter/internal/modules/discoverability/ports"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
)

type seoEntry struct {
	Locale        string `json:"locale"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	CanonicalBase string `json:"canonical_base"`
	Robots        string `json:"robots"`
}

// SEODefaults moves the search engine defaults of every language.
type SEODefaults struct {
	Source
	Service *seoapp.Service
}

func (SEODefaults) Name() string            { return "seo_defaults" }
func (SEODefaults) ReadPermission() string  { return discoverability.PermissionSEOReadOwn }
func (SEODefaults) WritePermission() string { return discoverability.PermissionSEOWriteOwn }

func (section SEODefaults) Export(ctx context.Context, actor domain.Actor) ([]json.RawMessage, error) {
	locales, err := section.Locales.ListEnabled(ctx)
	if err != nil {
		return nil, err
	}
	entries := []seoEntry{}
	for _, locale := range locales {
		defaults, err := section.current(ctx, actor, locale.ID)
		if err != nil {
			return nil, err
		}
		if defaults.Version > 0 {
			entries = append(entries, seoEntryOf(defaults, locale.Tag))
		}
	}
	return encodeAll(entries)
}

func (section SEODefaults) Compare(ctx context.Context, actor domain.Actor, raw json.RawMessage) (domain.ReportItem, error) {
	entry, _, current, err := section.find(ctx, actor, raw)
	item := domain.ReportItem{Key: entry.Locale, Outcome: domain.OutcomeCreate}
	if err != nil || current.Version == 0 {
		return item, err
	}
	return compared(item, entry, seoEntryOf(current, entry.Locale))
}

func (section SEODefaults) Apply(ctx context.Context, actor domain.Actor, raw json.RawMessage) error {
	entry, localeID, current, err := section.find(ctx, actor, raw)
	if err != nil {
		return err
	}
	_, err = section.Service.Update(ctx, seoapp.UpdateInput{
		AccountID: actor.AccountID, ActorUserID: actor.UserID, RequestID: actor.RequestID, LocaleID: localeID,
		Title: entry.Title, Description: entry.Description, CanonicalBase: entry.CanonicalBase, Robots: entry.Robots,
		ExpectedVersion: current.Version,
	})
	if errors.Is(err, discoverabilityports.ErrSEODefaultsConflict) {
		return ports.Problem(domain.NoteChangedMeanwhile)
	}
	return refusal(err, seoapp.ErrInvalidSEOSettings)
}

func (section SEODefaults) find(ctx context.Context, actor domain.Actor, raw json.RawMessage) (seoEntry, string, discoverabilitydomain.SEODefaults, error) {
	entry, err := decode[seoEntry](raw)
	if err != nil {
		return seoEntry{}, "", discoverabilitydomain.SEODefaults{}, err
	}
	localeID, err := section.localeID(ctx, entry.Locale)
	if err != nil {
		return entry, "", discoverabilitydomain.SEODefaults{}, err
	}
	current, err := section.current(ctx, actor, localeID)
	return entry, localeID, current, err
}

// current has version 0 when the language has no defaults yet.
func (section SEODefaults) current(ctx context.Context, actor domain.Actor, localeID string) (discoverabilitydomain.SEODefaults, error) {
	defaults, err := section.Service.Get(ctx, actor.AccountID, localeID)
	if errors.Is(err, discoverabilityports.ErrSEODefaultsNotFound) {
		return discoverabilitydomain.SEODefaults{}, nil
	}
	return defaults, err
}

func seoEntryOf(defaults discoverabilitydomain.SEODefaults, locale string) seoEntry {
	return seoEntry{
		Locale: locale, Title: defaults.Title, Description: defaults.Description,
		CanonicalBase: defaults.CanonicalBase, Robots: defaults.Robots,
	}
}
