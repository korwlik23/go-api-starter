package application

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
)

func (service *Service) ID() string { return "import_export.transfer" }

// Run does the next transfer. An interrupted import starts again from its
// first entry: what was already written then counts as unchanged.
func (service *Service) Run(ctx context.Context) error {
	now := service.Now().UTC()
	if err := service.Transfers.DeleteExpired(ctx, now); err != nil {
		return err
	}
	transfer, err := service.Transfers.Claim(ctx, now, now.Add(leaseDuration))
	if err != nil || transfer == nil {
		return err
	}
	work, cancel := context.WithTimeout(ctx, leaseDuration-leaseDuration/10)
	defer cancel()
	cause := service.do(work, transfer)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	switch {
	case cause == nil:
		transfer.Status = domain.StatusDone
	case errors.Is(cause, domain.ErrBundleTooLarge):
		transfer.Status, transfer.Failure = domain.StatusFailed, "too_large"
	case transfer.Attempts >= maxAttempts:
		transfer.Status, transfer.Failure = domain.StatusFailed, "unavailable"
	default:
		// The lease runs out and another run takes over.
		return cause
	}
	transfer.UpdatedAt = service.Now().UTC()
	err = service.Transactions.WithinTransaction(ctx, func(ctx context.Context) error {
		kept, err := service.Transfers.Finish(ctx, *transfer)
		if err != nil || !kept {
			return err
		}
		return service.Auditor.RecordTransfer(ctx, "transfers."+string(transfer.Kind)+"."+string(transfer.Status), *transfer)
	})
	return errors.Join(cause, err)
}

func (service *Service) do(ctx context.Context, transfer *domain.Transfer) (err error) {
	if transfer.Kind == domain.KindImport {
		transfer.Report, err = service.importAll(ctx, *transfer)
		return err
	}
	sections := domain.Sections{}
	for _, section := range service.Sections {
		entries, err := section.Export(ctx, transfer.Actor)
		if err != nil {
			return err
		}
		sections[section.Name()] = entries
	}
	transfer.Bundle, transfer.Checksum, err = domain.Seal(sections, service.Now())
	return err
}

func (service *Service) importAll(ctx context.Context, transfer domain.Transfer) (domain.Report, error) {
	sections, _, err := domain.Open(transfer.Bundle)
	if err != nil {
		return nil, err
	}
	report := domain.Report{}
	for _, item := range transfer.Report {
		if item.Note == domain.NoteUnknownSection {
			report = append(report, item)
		}
	}
	for _, section := range service.Sections {
		for _, entry := range sections[section.Name()] {
			item, err := service.importOne(ctx, transfer, section, entry)
			if err != nil {
				return nil, err
			}
			report = append(report, item)
		}
	}
	return report, nil
}

// importOne writes one entry in its own transaction, so a bad entry does not
// undo the good ones.
func (service *Service) importOne(ctx context.Context, transfer domain.Transfer, section ports.Section, entry json.RawMessage) (domain.ReportItem, error) {
	var item domain.ReportItem
	err := service.Transactions.WithinTransaction(ctx, func(ctx context.Context) (err error) {
		if item, err = section.Compare(ctx, transfer.Actor, entry); err != nil {
			return err
		}
		if item.Outcome != domain.OutcomeCreate && (item.Outcome != domain.OutcomeConflict || !transfer.Overwrite) {
			return nil
		}
		if err := section.Apply(ctx, transfer.Actor, entry); err != nil {
			return err
		}
		if item.Outcome == domain.OutcomeConflict {
			item.Outcome = domain.OutcomeOverwritten
		}
		return nil
	})
	return settle(section, item, err)
}

func settle(section ports.Section, item domain.ReportItem, err error) (domain.ReportItem, error) {
	item.Section = section.Name()
	var problem ports.Problem
	if errors.As(err, &problem) {
		item.Outcome, item.Note = domain.OutcomeBlocked, string(problem)
		return item, nil
	}
	return item, err
}

var _ interface {
	ID() string
	Run(context.Context) error
} = (*Service)(nil)
