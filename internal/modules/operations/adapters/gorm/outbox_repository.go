package gorm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/operations/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
)

const (
	outboxTable   = "outbox_events"
	outboxPending = "pending"
	outboxDone    = "done"
	outboxFailed  = "failed"
	// claimCandidates lets a dispatcher pass over events that another one
	// claimed first.
	claimCandidates = 10
)

var ErrInvalidOutboxRepository = errors.New("operations: invalid outbox repository")

type OutboxRepository struct{ connections database.ConnectionProvider }

type outboxRecord struct {
	ID         databaseid.ID `gorm:"column:id"`
	Name       string        `gorm:"column:name"`
	AccountID  databaseid.ID `gorm:"column:account_id"`
	SubjectID  databaseid.ID `gorm:"column:subject_id"`
	Data       []byte        `gorm:"column:data"`
	Attempts   int           `gorm:"column:attempts"`
	OccurredAt time.Time     `gorm:"column:occurred_at"`
}

func NewOutboxRepository(connections database.ConnectionProvider) (*OutboxRepository, error) {
	if connections == nil {
		return nil, ErrInvalidOutboxRepository
	}
	return &OutboxRepository{connections: connections}, nil
}

func (repository *OutboxRepository) Append(ctx context.Context, event events.Event) error {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return err
	}
	data, err := json.Marshal(event.Data)
	if err != nil {
		return events.ErrInvalidEvent
	}
	values := map[string]any{
		"name": event.Name, "data": string(data), "state": outboxPending, "attempts": 0,
		"available_at": event.OccurredAt, "occurred_at": event.OccurredAt, "updated_at": event.OccurredAt,
	}
	for column, id := range map[string]string{"id": event.ID, "account_id": event.AccountID, "subject_id": event.SubjectID} {
		if values[column], err = databaseid.Encode(db.Dialector.Name(), id); err != nil {
			return events.ErrInvalidEvent
		}
	}
	if err := db.Table(outboxTable).Create(values).Error; err != nil {
		return fmt.Errorf("append outbox event: %w", err)
	}
	return nil
}

func (repository *OutboxRepository) ClaimNext(ctx context.Context, now, leaseUntil time.Time) (*ports.ClaimedEvent, error) {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return nil, err
	}
	var candidates []outboxRecord
	if err := db.Table(outboxTable).Select("id, name, account_id, subject_id, data, attempts, occurred_at").
		Where("state = ? AND available_at <= ?", outboxPending, now).
		Order("available_at, id").Limit(claimCandidates).Find(&candidates).Error; err != nil {
		return nil, fmt.Errorf("find due outbox event: %w", err)
	}
	for _, candidate := range candidates {
		// Counting the attempt makes the claim: of two dispatchers that read the
		// same row, only one still finds the old count.
		claimed, err := repository.update(ctx, candidate.ID.String(), candidate.Attempts, map[string]any{
			"attempts": candidate.Attempts + 1, "available_at": leaseUntil, "updated_at": now,
		})
		if err != nil {
			return nil, err
		}
		if !claimed {
			continue
		}
		event := events.Event{
			ID: candidate.ID.String(), Name: candidate.Name, AccountID: candidate.AccountID.String(),
			SubjectID: candidate.SubjectID.String(), OccurredAt: candidate.OccurredAt.UTC(),
		}
		if err := json.Unmarshal(candidate.Data, &event.Data); err != nil {
			return nil, fmt.Errorf("decode outbox event %s: %w", event.ID, err)
		}
		return &ports.ClaimedEvent{Event: event, Attempts: candidate.Attempts + 1}, nil
	}
	return nil, nil
}

func (repository *OutboxRepository) Complete(ctx context.Context, eventID string, attempts int, at time.Time) error {
	_, err := repository.update(ctx, eventID, attempts, map[string]any{
		"state": outboxDone, "last_error": nil, "updated_at": at,
	})
	return err
}

func (repository *OutboxRepository) Fail(ctx context.Context, failure ports.OutboxFailure) error {
	values := map[string]any{"last_error": failure.Reason, "updated_at": failure.At}
	if failure.RetryAt == nil {
		values["state"] = outboxFailed
	} else {
		values["available_at"] = *failure.RetryAt
	}
	_, err := repository.update(ctx, failure.EventID, failure.Attempts, values)
	return err
}

func (repository *OutboxRepository) DeleteCompletedBefore(ctx context.Context, before time.Time) error {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return err
	}
	if err := db.Table(outboxTable).Where("state = ? AND updated_at < ?", outboxDone, before).
		Delete(nil).Error; err != nil {
		return fmt.Errorf("delete completed outbox events: %w", err)
	}
	return nil
}

// update changes a pending event only while attempts is unchanged. A dispatcher
// whose lease ran out therefore cannot overwrite the result of the next one.
func (repository *OutboxRepository) update(ctx context.Context, eventID string, attempts int, values map[string]any) (bool, error) {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return false, err
	}
	id, err := databaseid.Encode(db.Dialector.Name(), eventID)
	if err != nil {
		return false, events.ErrInvalidEvent
	}
	result := db.Table(outboxTable).
		Where("id = ? AND state = ? AND attempts = ?", id, outboxPending, attempts).Updates(values)
	if result.Error != nil {
		return false, fmt.Errorf("update outbox event: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}

var _ ports.OutboxRepository = (*OutboxRepository)(nil)
