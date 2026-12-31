package sections

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
	"github.com/korwlik23/go-api-starter/internal/modules/navigation"
	menusapp "github.com/korwlik23/go-api-starter/internal/modules/navigation/application/menus"
	navigationdomain "github.com/korwlik23/go-api-starter/internal/modules/navigation/domain"
	navigationports "github.com/korwlik23/go-api-starter/internal/modules/navigation/ports"
)

type menuEntry struct {
	Key     string      `json:"key"`
	Locale  string      `json:"locale"`
	Name    string      `json:"name"`
	Enabled bool        `json:"enabled"`
	Items   []menuLinks `json:"items"`
}

type menuLinks struct {
	Label      string                      `json:"label"`
	TargetKind navigationdomain.TargetKind `json:"target_kind"`
	Target     string                      `json:"target"`
	Position   int64                       `json:"position"`
	Enabled    bool                        `json:"enabled"`
	Children   []menuLinks                 `json:"children"`
}

type Menus struct {
	Source
	Service *menusapp.Service
}

func (Menus) Name() string            { return "menus" }
func (Menus) ReadPermission() string  { return navigation.PermissionMenusReadOwn }
func (Menus) WritePermission() string { return navigation.PermissionMenusWriteOwn }

func (section Menus) Export(ctx context.Context, actor domain.Actor) ([]json.RawMessage, error) {
	locales, err := section.Locales.ListEnabled(ctx)
	if err != nil {
		return nil, err
	}
	entries := []menuEntry{}
	for _, locale := range locales {
		input := menusapp.ListInput{AccountID: actor.AccountID, LocaleID: locale.ID, Limit: pageSize}
		for {
			page, err := section.Service.List(ctx, input)
			if err != nil {
				return nil, err
			}
			for _, item := range page.Items {
				menu, err := section.Service.Get(ctx, actor.AccountID, item.ID)
				if errors.Is(err, navigationports.ErrMenuNotFound) {
					continue
				}
				if err != nil {
					return nil, err
				}
				entries = append(entries, menuEntryOf(menu, locale.Tag))
			}
			if page.Next == nil {
				break
			}
			input.After = page.Next
		}
	}
	return encodeAll(entries)
}

func (section Menus) Compare(ctx context.Context, actor domain.Actor, raw json.RawMessage) (domain.ReportItem, error) {
	entry, _, current, err := section.find(ctx, actor, raw)
	item := domain.ReportItem{Key: entry.Key + " (" + entry.Locale + ")", Outcome: domain.OutcomeCreate}
	if err != nil || current == nil {
		return item, err
	}
	entry.Items = filled(entry.Items)
	return compared(item, entry, menuEntryOf(*current, entry.Locale))
}

func (section Menus) Apply(ctx context.Context, actor domain.Actor, raw json.RawMessage) error {
	entry, localeID, current, err := section.find(ctx, actor, raw)
	if err != nil {
		return err
	}
	if current == nil {
		_, err = section.Service.Create(ctx, menusapp.CreateInput{
			AccountID: actor.AccountID, ActorUserID: actor.UserID, RequestID: actor.RequestID, LocaleID: localeID,
			Key: entry.Key, Name: entry.Name, Enabled: entry.Enabled, Items: menuInputs(entry.Items),
		})
	} else {
		_, err = section.Service.Update(ctx, menusapp.UpdateInput{
			AccountID: actor.AccountID, ActorUserID: actor.UserID, RequestID: actor.RequestID, LocaleID: localeID,
			MenuID: current.ID, ExpectedVersion: current.Version,
			Key: entry.Key, Name: entry.Name, Enabled: entry.Enabled, Items: menuInputs(entry.Items),
		})
	}
	if errors.Is(err, navigationports.ErrMenuConflict) {
		return ports.Problem(domain.NoteChangedMeanwhile)
	}
	return refusal(err, menusapp.ErrInvalidMenuMutation, navigationdomain.ErrInvalidMenu, navigationdomain.ErrInvalidMenuItem,
		navigationdomain.ErrMenuTreeTooDeep, navigationdomain.ErrMenuTreeOrder)
}

func (section Menus) find(ctx context.Context, actor domain.Actor, raw json.RawMessage) (menuEntry, string, *navigationdomain.Menu, error) {
	entry, err := decode[menuEntry](raw)
	if err != nil {
		return menuEntry{}, "", nil, err
	}
	localeID, err := section.localeID(ctx, entry.Locale)
	if err != nil {
		return entry, "", nil, err
	}
	id, err := section.findID(ctx, "navigation_menus", match{"account_id": actor.AccountID, "locale_id": localeID, "menu_key": entry.Key})
	if err != nil || id == "" {
		return entry, localeID, nil, err
	}
	menu, err := section.Service.Get(ctx, actor.AccountID, id)
	return entry, localeID, &menu, err
}

func menuEntryOf(menu navigationdomain.Menu, locale string) menuEntry {
	return menuEntry{Key: menu.Key, Locale: locale, Name: menu.Name, Enabled: menu.Enabled, Items: menuLinksOf(menu.Items)}
}

func menuLinksOf(items []navigationdomain.MenuItem) []menuLinks {
	links := make([]menuLinks, 0, len(items))
	for _, item := range items {
		links = append(links, menuLinks{
			Label: item.Label, TargetKind: item.TargetKind, Target: item.Target,
			Position: item.Position, Enabled: item.Enabled, Children: menuLinksOf(item.Children),
		})
	}
	return links
}

func menuInputs(links []menuLinks) []menusapp.ItemInput {
	inputs := make([]menusapp.ItemInput, 0, len(links))
	for _, link := range links {
		inputs = append(inputs, menusapp.ItemInput{
			Label: link.Label, TargetKind: link.TargetKind, Target: link.Target,
			Position: link.Position, Enabled: link.Enabled, Children: menuInputs(link.Children),
		})
	}
	return inputs
}

// filled writes missing lists as empty ones, so that both compare equal.
func filled(links []menuLinks) []menuLinks {
	result := make([]menuLinks, 0, len(links))
	for _, link := range links {
		link.Children = filled(link.Children)
		result = append(result, link)
	}
	return result
}
