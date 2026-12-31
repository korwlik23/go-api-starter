package sections

import (
	"context"
	"encoding/json"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
	"github.com/korwlik23/go-api-starter/internal/modules/media"
	mediaports "github.com/korwlik23/go-api-starter/internal/modules/media/ports"
)

type mediaEntry struct {
	ID       string `json:"id"`
	Name     string `json:"original_name"`
	MIMEType string `json:"mime_type"`
	ByteSize int64  `json:"byte_size"`
	SHA256   string `json:"sha256"`
	Width    int64  `json:"width"`
	Height   int64  `json:"height"`
}

// Media lists the files that content refers to. The files themselves are not
// part of a bundle, so an import only reports which ones are missing.
type Media struct {
	Source
	Assets mediaports.AssetRepository
}

func (Media) Name() string            { return "media" }
func (Media) ReadPermission() string  { return media.PermissionAssetsReadOwn }
func (Media) WritePermission() string { return media.PermissionAssetsReadOwn }

func (section Media) Export(ctx context.Context, actor domain.Actor) ([]json.RawMessage, error) {
	entries := []mediaEntry{}
	query := mediaports.AssetListQuery{AccountID: actor.AccountID, Limit: pageSize}
	for {
		page, err := section.Assets.ListAssets(ctx, query)
		if err != nil {
			return nil, err
		}
		for _, asset := range page.Items {
			entries = append(entries, mediaEntry{
				ID: asset.ID, Name: asset.OriginalName, MIMEType: asset.MIMEType, ByteSize: asset.ByteSize,
				SHA256: asset.SHA256, Width: asset.Width, Height: asset.Height,
			})
		}
		if page.Next == nil {
			return encodeAll(entries)
		}
		query.After = page.Next
	}
}

func (section Media) Compare(ctx context.Context, actor domain.Actor, raw json.RawMessage) (domain.ReportItem, error) {
	entry, err := decode[mediaEntry](raw)
	if err != nil {
		return domain.ReportItem{}, err
	}
	item := domain.ReportItem{Key: entry.Name, Outcome: domain.OutcomeUnchanged}
	id, err := section.findID(ctx, "media_assets", match{"account_id": actor.AccountID, "id": entry.ID})
	if err == nil && id == "" {
		err = ports.Problem(domain.NoteFileNeeded)
	}
	return item, err
}

func (Media) Apply(context.Context, domain.Actor, json.RawMessage) error {
	return ports.Problem(domain.NoteFileNeeded)
}
