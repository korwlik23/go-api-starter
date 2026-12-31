package application

import (
	"context"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
)

func (service *Service) List(ctx context.Context, accountID string, kind domain.Kind) ([]domain.Transfer, error) {
	return service.Transfers.List(ctx, accountID, kind, keepAtMost)
}

func (service *Service) Import(ctx context.Context, accountID, id string) (domain.Transfer, error) {
	return service.Transfers.Find(ctx, accountID, domain.KindImport, id)
}

// ExportFile answers a finished export with its bundle.
func (service *Service) ExportFile(ctx context.Context, accountID, id string) (domain.Transfer, error) {
	transfer, err := service.Transfers.Find(ctx, accountID, domain.KindExport, id)
	if err != nil {
		return domain.Transfer{}, err
	}
	if transfer.Status != domain.StatusDone {
		return domain.Transfer{}, domain.ErrTransferState
	}
	return transfer, nil
}
