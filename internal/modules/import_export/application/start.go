package application

import (
	"context"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
)

// StartExport queues an export. The person must be allowed to read everything
// that goes into the file.
func (service *Service) StartExport(ctx context.Context, actor domain.Actor) (domain.Transfer, error) {
	for _, section := range service.Sections {
		if err := service.require(ctx, actor, section.ReadPermission()); err != nil {
			return domain.Transfer{}, err
		}
	}
	return service.store(ctx, domain.Transfer{Actor: actor, Kind: domain.KindExport, Status: domain.StatusQueued}, "transfers.export.requested")
}

// ReviewImport reads a bundle and reports what an import would do. Nothing
// changes until ConfirmImport.
func (service *Service) ReviewImport(ctx context.Context, actor domain.Actor, content []byte) (domain.Transfer, error) {
	sections, checksum, err := domain.Open(content)
	if err != nil {
		return domain.Transfer{}, err
	}
	if err := service.requireWrite(ctx, actor, sections); err != nil {
		return domain.Transfer{}, err
	}
	report := domain.Report{}
	for name, entries := range sections {
		if service.section(name) == nil {
			for range entries {
				report = append(report, domain.ReportItem{Section: "other", Outcome: domain.OutcomeBlocked, Note: domain.NoteUnknownSection})
			}
		}
	}
	for _, section := range service.Sections {
		for _, entry := range sections[section.Name()] {
			item, err := section.Compare(ctx, actor, entry)
			if item, err = settle(section, item, err); err != nil {
				return domain.Transfer{}, err
			}
			report = append(report, item)
		}
	}
	return service.store(ctx, domain.Transfer{
		Actor: actor, Kind: domain.KindImport, Status: domain.StatusReviewed,
		Bundle: content, Checksum: checksum, Report: report,
	}, "transfers.import.reviewed")
}

func (service *Service) ConfirmImport(ctx context.Context, actor domain.Actor, id string, overwrite bool) (domain.Transfer, error) {
	transfer, err := service.Transfers.Find(ctx, actor.AccountID, domain.KindImport, id)
	if err != nil {
		return domain.Transfer{}, err
	}
	sections, _, err := domain.Open(transfer.Bundle)
	if err != nil {
		return domain.Transfer{}, err
	}
	if err := service.requireWrite(ctx, actor, sections); err != nil {
		return domain.Transfer{}, err
	}
	err = service.Transactions.WithinTransaction(ctx, func(ctx context.Context) error {
		confirmed, err := service.Transfers.Confirm(ctx, id, actor, overwrite, service.Now().UTC())
		if err != nil {
			return err
		}
		if !confirmed {
			return domain.ErrTransferState
		}
		transfer.Status, transfer.Overwrite, transfer.Actor = domain.StatusQueued, overwrite, actor
		return service.Auditor.RecordTransfer(ctx, "transfers.import.confirmed", transfer)
	})
	return transfer, err
}

func (service *Service) store(ctx context.Context, transfer domain.Transfer, action string) (domain.Transfer, error) {
	id, err := service.NewID()
	if err != nil {
		return domain.Transfer{}, err
	}
	now := service.Now().UTC()
	transfer.ID, transfer.CreatedAt, transfer.UpdatedAt, transfer.ExpiresAt = id, now, now, now.Add(keepFor)
	err = service.Transactions.WithinTransaction(ctx, func(ctx context.Context) error {
		kept, err := service.Transfers.Count(ctx, transfer.Actor.AccountID)
		if err != nil {
			return err
		}
		if kept >= keepAtMost {
			return domain.ErrTooManyTransfers
		}
		if err := service.Transfers.Create(ctx, transfer); err != nil {
			return err
		}
		return service.Auditor.RecordTransfer(ctx, action, transfer)
	})
	return transfer, err
}

func (service *Service) requireWrite(ctx context.Context, actor domain.Actor, sections domain.Sections) error {
	for _, section := range service.Sections {
		if len(sections[section.Name()]) == 0 {
			continue
		}
		if err := service.require(ctx, actor, section.WritePermission()); err != nil {
			return err
		}
	}
	return nil
}

func (service *Service) require(ctx context.Context, actor domain.Actor, permission string) error {
	allowed, err := service.Authorizer.Allowed(ctx, actor, permission)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrDenied
	}
	return nil
}

func (service *Service) section(name string) ports.Section {
	for _, section := range service.Sections {
		if section.Name() == name {
			return section
		}
	}
	return nil
}
