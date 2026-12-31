package sections

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
	"github.com/korwlik23/go-api-starter/internal/modules/settings"
	settingsapp "github.com/korwlik23/go-api-starter/internal/modules/settings/application"
	settingsdomain "github.com/korwlik23/go-api-starter/internal/modules/settings/domain"
)

type settingEntry struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Settings moves the global settings. Keys that look like secrets are never
// written to a file and never read from one.
type Settings struct{ Service *settingsapp.Service }

func (Settings) Name() string            { return "settings" }
func (Settings) ReadPermission() string  { return settings.PermissionReadSystem }
func (Settings) WritePermission() string { return settings.PermissionManageSystem }

func (section Settings) Export(ctx context.Context, actor domain.Actor) ([]json.RawMessage, error) {
	stored, err := section.Service.List(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	entries := []settingEntry{}
	for _, setting := range stored {
		if settingsdomain.ValidateKey(setting.Key) == nil {
			entries = append(entries, settingEntry{Key: setting.Key, Value: setting.Value})
		}
	}
	return encodeAll(entries)
}

func (section Settings) Compare(ctx context.Context, actor domain.Actor, raw json.RawMessage) (domain.ReportItem, error) {
	entry, current, err := section.find(ctx, actor, raw)
	item := domain.ReportItem{Key: entry.Key, Outcome: domain.OutcomeCreate}
	if err != nil || current.Version == 0 {
		return item, err
	}
	return compared(item, entry, settingEntry{Key: current.Key, Value: current.Value})
}

func (section Settings) Apply(ctx context.Context, actor domain.Actor, raw json.RawMessage) error {
	entry, current, err := section.find(ctx, actor, raw)
	if err != nil {
		return err
	}
	_, err = section.Service.Update(ctx, actor.UserID, entry.Key, entry.Value, actor.RequestID, current.Version)
	switch {
	case errors.Is(err, settingsdomain.ErrVersionConflict):
		return ports.Problem(domain.NoteChangedMeanwhile)
	case errors.Is(err, settingsapp.ErrDenied):
		return ports.Problem(domain.NoteDenied)
	}
	return refusal(err)
}

func (section Settings) find(ctx context.Context, actor domain.Actor, raw json.RawMessage) (settingEntry, settingsdomain.Setting, error) {
	entry, err := decode[settingEntry](raw)
	if err != nil {
		return settingEntry{}, settingsdomain.Setting{}, err
	}
	if settingsdomain.ValidateValue(entry.Key, entry.Value) != nil {
		return settingEntry{}, settingsdomain.Setting{}, ports.Problem(domain.NoteInvalid)
	}
	stored, err := section.Service.List(ctx, actor.UserID)
	if errors.Is(err, settingsapp.ErrDenied) {
		return entry, settingsdomain.Setting{}, ports.Problem(domain.NoteDenied)
	}
	for _, setting := range stored {
		if setting.Key == entry.Key {
			return entry, setting, err
		}
	}
	return entry, settingsdomain.Setting{}, err
}
