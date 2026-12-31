package sections

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/korwlik23/go-api-starter/internal/modules/discoverability"
	redirectsapp "github.com/korwlik23/go-api-starter/internal/modules/discoverability/application/redirects"
	discoverabilitydomain "github.com/korwlik23/go-api-starter/internal/modules/discoverability/domain"
	discoverabilityports "github.com/korwlik23/go-api-starter/internal/modules/discoverability/ports"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
)

type redirectEntry struct {
	Locale      string                           `json:"locale"`
	Source      string                           `json:"source_path"`
	Destination string                           `json:"destination_path"`
	StatusCode  discoverabilitydomain.StatusCode `json:"status_code"`
	Enabled     bool                             `json:"enabled"`
}

type Redirects struct {
	Source
	Service *redirectsapp.Service
}

func (Redirects) Name() string            { return "redirects" }
func (Redirects) ReadPermission() string  { return discoverability.PermissionRedirectsReadOwn }
func (Redirects) WritePermission() string { return discoverability.PermissionRedirectsWriteOwn }

func (section Redirects) Export(ctx context.Context, actor domain.Actor) ([]json.RawMessage, error) {
	locales, err := section.Locales.ListEnabled(ctx)
	if err != nil {
		return nil, err
	}
	entries := []redirectEntry{}
	for _, locale := range locales {
		input := redirectsapp.ListInput{AccountID: actor.AccountID, LocaleID: locale.ID, Limit: pageSize}
		for {
			page, err := section.Service.List(ctx, input)
			if err != nil {
				return nil, err
			}
			for _, redirect := range page.Items {
				entries = append(entries, redirectEntryOf(redirect, locale.Tag))
			}
			if page.Next == nil {
				break
			}
			input.After = page.Next
		}
	}
	return encodeAll(entries)
}

func (section Redirects) Compare(ctx context.Context, actor domain.Actor, raw json.RawMessage) (domain.ReportItem, error) {
	entry, _, current, err := section.find(ctx, actor, raw)
	item := domain.ReportItem{Key: entry.Source + " (" + entry.Locale + ")", Outcome: domain.OutcomeCreate}
	if err != nil || current == nil {
		return item, err
	}
	return compared(item, entry, redirectEntryOf(*current, entry.Locale))
}

func (section Redirects) Apply(ctx context.Context, actor domain.Actor, raw json.RawMessage) error {
	entry, localeID, current, err := section.find(ctx, actor, raw)
	if err != nil {
		return err
	}
	if current == nil {
		_, err = section.Service.Create(ctx, redirectsapp.CreateInput{
			AccountID: actor.AccountID, ActorUserID: actor.UserID, RequestID: actor.RequestID, LocaleID: localeID,
			SourcePath: entry.Source, DestinationPath: entry.Destination, StatusCode: entry.StatusCode, Enabled: entry.Enabled,
		})
	} else {
		_, err = section.Service.Update(ctx, redirectsapp.UpdateInput{
			AccountID: actor.AccountID, ActorUserID: actor.UserID, RequestID: actor.RequestID, LocaleID: localeID,
			RedirectID: current.ID, ExpectedVersion: current.Version,
			SourcePath: entry.Source, DestinationPath: entry.Destination, StatusCode: entry.StatusCode, Enabled: entry.Enabled,
		})
	}
	if errors.Is(err, discoverabilityports.ErrRedirectConflict) {
		return ports.Problem(domain.NoteChangedMeanwhile)
	}
	return refusal(err, redirectsapp.ErrInvalidRedirectMutation)
}

func (section Redirects) find(ctx context.Context, actor domain.Actor, raw json.RawMessage) (redirectEntry, string, *discoverabilitydomain.Redirect, error) {
	entry, err := decode[redirectEntry](raw)
	if err != nil {
		return redirectEntry{}, "", nil, err
	}
	localeID, err := section.localeID(ctx, entry.Locale)
	if err != nil {
		return entry, "", nil, err
	}
	id, err := section.findID(ctx, "discoverability_redirects", match{"account_id": actor.AccountID, "locale_id": localeID, "source_path": entry.Source})
	if err != nil || id == "" {
		return entry, localeID, nil, err
	}
	redirect, err := section.Service.Get(ctx, actor.AccountID, id)
	return entry, localeID, &redirect, err
}

func redirectEntryOf(redirect discoverabilitydomain.Redirect, locale string) redirectEntry {
	return redirectEntry{
		Locale: locale, Source: redirect.SourcePath, Destination: redirect.DestinationPath,
		StatusCode: redirect.StatusCode, Enabled: redirect.Enabled,
	}
}
