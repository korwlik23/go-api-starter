// Package gorm stores transfers in the SQL database of the application.
package gorm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	gormdb "gorm.io/gorm"
)

const (
	table       = "import_export_transfers"
	listColumns = "id, account_id, user_id, request_id, kind, status, overwrite, checksum, report, failure, attempts, created_at, updated_at, expires_at"
)

var ErrInvalidRepository = errors.New("import_export: invalid repository")

type Transfers struct{ connections database.ConnectionProvider }

type record struct {
	ID        databaseid.ID `gorm:"column:id"`
	AccountID databaseid.ID `gorm:"column:account_id"`
	UserID    databaseid.ID `gorm:"column:user_id"`
	RequestID string        `gorm:"column:request_id"`
	Kind      string        `gorm:"column:kind"`
	Status    string        `gorm:"column:status"`
	Overwrite bool          `gorm:"column:overwrite"`
	Bundle    string        `gorm:"column:bundle"`
	Checksum  string        `gorm:"column:checksum"`
	Report    string        `gorm:"column:report"`
	Failure   string        `gorm:"column:failure"`
	Attempts  int           `gorm:"column:attempts"`
	CreatedAt time.Time     `gorm:"column:created_at"`
	UpdatedAt time.Time     `gorm:"column:updated_at"`
	ExpiresAt time.Time     `gorm:"column:expires_at"`
}

func NewTransfers(connections database.ConnectionProvider) (*Transfers, error) {
	if connections == nil {
		return nil, ErrInvalidRepository
	}
	return &Transfers{connections: connections}, nil
}

func (repository *Transfers) Create(ctx context.Context, transfer domain.Transfer) error {
	db, ids, err := repository.encode(ctx, transfer.ID, transfer.Actor.AccountID, transfer.Actor.UserID)
	if err != nil {
		return err
	}
	report, err := json.Marshal(transfer.Report)
	if err != nil {
		return err
	}
	if err := db.Table(table).Create(map[string]any{
		"id": ids[0], "account_id": ids[1], "user_id": ids[2], "request_id": transfer.Actor.RequestID,
		"kind": string(transfer.Kind), "status": string(transfer.Status), "overwrite": transfer.Overwrite,
		"bundle": string(transfer.Bundle), "checksum": transfer.Checksum, "report": string(report), "failure": "",
		"attempts": 0, "lease_until": transfer.CreatedAt, "created_at": transfer.CreatedAt,
		"updated_at": transfer.UpdatedAt, "expires_at": transfer.ExpiresAt,
	}).Error; err != nil {
		return fmt.Errorf("store transfer: %w", err)
	}
	return nil
}

func (repository *Transfers) Count(ctx context.Context, accountID string) (count int64, err error) {
	db, ids, err := repository.encode(ctx, accountID)
	if err != nil {
		return 0, err
	}
	if err := db.Table(table).Where("account_id = ?", ids[0]).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("count transfers: %w", err)
	}
	return count, nil
}

func (repository *Transfers) List(ctx context.Context, accountID string, kind domain.Kind, limit int) ([]domain.Transfer, error) {
	db, ids, err := repository.encode(ctx, accountID)
	if err != nil {
		return nil, err
	}
	var records []record
	if err := db.Table(table).Select(listColumns).Where("account_id = ? AND kind = ?", ids[0], string(kind)).
		Order("created_at DESC, id DESC").Limit(limit).Find(&records).Error; err != nil {
		return nil, fmt.Errorf("list transfers: %w", err)
	}
	transfers := make([]domain.Transfer, 0, len(records))
	for _, stored := range records {
		transfer, err := stored.transfer()
		if err != nil {
			return nil, err
		}
		transfers = append(transfers, transfer)
	}
	return transfers, nil
}

func (repository *Transfers) Find(ctx context.Context, accountID string, kind domain.Kind, id string) (domain.Transfer, error) {
	db, ids, err := repository.encode(ctx, accountID, id)
	if err != nil {
		return domain.Transfer{}, err
	}
	var stored record
	err = db.Table(table).Where("account_id = ? AND id = ? AND kind = ?", ids[0], ids[1], string(kind)).Take(&stored).Error
	if errors.Is(err, gormdb.ErrRecordNotFound) {
		return domain.Transfer{}, domain.ErrTransferNotFound
	}
	if err != nil {
		return domain.Transfer{}, fmt.Errorf("find transfer: %w", err)
	}
	return stored.transfer()
}

func (repository *Transfers) Confirm(ctx context.Context, id string, actor domain.Actor, overwrite bool, now time.Time) (bool, error) {
	db, ids, err := repository.encode(ctx, id, actor.AccountID, actor.UserID)
	if err != nil {
		return false, err
	}
	result := db.Table(table).
		Where("id = ? AND account_id = ? AND kind = ? AND status = ?", ids[0], ids[1], string(domain.KindImport), string(domain.StatusReviewed)).
		Updates(map[string]any{
			"status": string(domain.StatusQueued), "overwrite": overwrite, "user_id": ids[2],
			"request_id": actor.RequestID, "updated_at": now,
		})
	if result.Error != nil {
		return false, fmt.Errorf("confirm transfer: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}

func (repository *Transfers) Claim(ctx context.Context, now, leaseUntil time.Time) (*domain.Transfer, error) {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return nil, err
	}
	var stored []record
	if err := db.Table(table).
		Where("status = ? OR (status = ? AND lease_until <= ?)", string(domain.StatusQueued), string(domain.StatusRunning), now).
		Order("created_at, id").Limit(1).Find(&stored).Error; err != nil {
		return nil, fmt.Errorf("find next transfer: %w", err)
	}
	if len(stored) == 0 {
		return nil, nil
	}
	transfer, err := stored[0].transfer()
	if err != nil {
		return nil, err
	}
	// Counting the attempt makes the claim: only one worker finds the old count.
	won, err := repository.update(ctx, transfer.ID, transfer.Status, transfer.Attempts, map[string]any{
		"status": string(domain.StatusRunning), "attempts": transfer.Attempts + 1, "lease_until": leaseUntil, "updated_at": now,
	})
	if err != nil || !won {
		return nil, err
	}
	transfer.Status = domain.StatusRunning
	transfer.Attempts++
	return &transfer, nil
}

func (repository *Transfers) Finish(ctx context.Context, transfer domain.Transfer) (bool, error) {
	report, err := json.Marshal(transfer.Report)
	if err != nil {
		return false, err
	}
	return repository.update(ctx, transfer.ID, domain.StatusRunning, transfer.Attempts, map[string]any{
		"status": string(transfer.Status), "bundle": string(transfer.Bundle), "checksum": transfer.Checksum,
		"report": string(report), "failure": transfer.Failure, "updated_at": transfer.UpdatedAt,
	})
}

func (repository *Transfers) DeleteExpired(ctx context.Context, now time.Time) error {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return err
	}
	if err := db.Table(table).Where("expires_at <= ?", now).Delete(nil).Error; err != nil {
		return fmt.Errorf("delete old transfers: %w", err)
	}
	return nil
}

func (repository *Transfers) update(ctx context.Context, id string, status domain.Status, attempts int, values map[string]any) (bool, error) {
	db, ids, err := repository.encode(ctx, id)
	if err != nil {
		return false, err
	}
	result := db.Table(table).Where("id = ? AND status = ? AND attempts = ?", ids[0], string(status), attempts).Updates(values)
	if result.Error != nil {
		return false, fmt.Errorf("update transfer: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}

func (repository *Transfers) encode(ctx context.Context, ids ...string) (*gormdb.DB, []any, error) {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return nil, nil, err
	}
	encoded := make([]any, 0, len(ids))
	for _, id := range ids {
		value, err := databaseid.Encode(db.Dialector.Name(), id)
		if err != nil {
			return nil, nil, domain.ErrTransferNotFound
		}
		encoded = append(encoded, value)
	}
	return db, encoded, nil
}

func (stored record) transfer() (domain.Transfer, error) {
	transfer := domain.Transfer{
		ID:    stored.ID.String(),
		Actor: domain.Actor{UserID: stored.UserID.String(), AccountID: stored.AccountID.String(), RequestID: stored.RequestID},
		Kind:  domain.Kind(stored.Kind), Status: domain.Status(stored.Status), Overwrite: stored.Overwrite,
		Bundle: []byte(stored.Bundle), Checksum: stored.Checksum, Failure: stored.Failure, Attempts: stored.Attempts,
		CreatedAt: stored.CreatedAt.UTC(), UpdatedAt: stored.UpdatedAt.UTC(), ExpiresAt: stored.ExpiresAt.UTC(),
	}
	if err := json.Unmarshal([]byte(stored.Report), &transfer.Report); err != nil {
		return domain.Transfer{}, fmt.Errorf("read transfer report: %w", err)
	}
	return transfer, nil
}

var _ ports.TransferRepository = (*Transfers)(nil)
