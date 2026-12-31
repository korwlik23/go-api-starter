package gorm

import (
	"context"
	"fmt"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	gormdb "gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	deliveryTable = "webhook_deliveries"
	logColumns    = "id, endpoint_id, event_id, event_type, state, attempts, next_attempt_at, last_status_code, " +
		"last_latency_ms, last_failure, last_response, last_attempt_at, created_at, updated_at"
)

type DeliveryRepository struct{ connections database.ConnectionProvider }

type deliveryRecord struct {
	ID             databaseid.ID `gorm:"column:id"`
	EndpointID     databaseid.ID `gorm:"column:endpoint_id"`
	EventID        databaseid.ID `gorm:"column:event_id"`
	EventType      string        `gorm:"column:event_type"`
	Payload        string        `gorm:"column:payload"`
	State          string        `gorm:"column:state"`
	Attempts       int           `gorm:"column:attempts"`
	NextAttemptAt  time.Time     `gorm:"column:next_attempt_at"`
	LastStatusCode *int          `gorm:"column:last_status_code"`
	LastLatencyMS  *int64        `gorm:"column:last_latency_ms"`
	LastFailure    *string       `gorm:"column:last_failure"`
	LastResponse   *string       `gorm:"column:last_response"`
	LastAttemptAt  *time.Time    `gorm:"column:last_attempt_at"`
	CreatedAt      time.Time     `gorm:"column:created_at"`
	UpdatedAt      time.Time     `gorm:"column:updated_at"`
}

func NewDeliveryRepository(connections database.ConnectionProvider) (*DeliveryRepository, error) {
	if connections == nil {
		return nil, ErrInvalidRepository
	}
	return &DeliveryRepository{connections: connections}, nil
}

func (repository *DeliveryRepository) Enqueue(ctx context.Context, deliveries []domain.Delivery) error {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return err
	}
	for _, delivery := range deliveries {
		values := map[string]any{
			"event_type": delivery.EventType, "payload": string(delivery.Payload), "state": string(delivery.State),
			"attempts": delivery.Attempts, "next_attempt_at": delivery.NextAttemptAt,
			"created_at": delivery.CreatedAt, "updated_at": delivery.UpdatedAt,
		}
		for column, id := range map[string]string{"id": delivery.ID, "endpoint_id": delivery.EndpointID, "event_id": delivery.EventID} {
			if values[column], err = databaseid.Encode(db.Dialector.Name(), id); err != nil {
				return fmt.Errorf("queue webhook delivery: %w", err)
			}
		}
		// MySQL has no DO NOTHING; writing the key onto itself changes nothing.
		repeat := clause.OnConflict{
			Columns:   []clause.Column{{Name: "endpoint_id"}, {Name: "event_id"}},
			DoUpdates: clause.Assignments(map[string]any{"event_type": gormdb.Expr(deliveryTable + ".event_type")}),
		}
		if err := db.Table(deliveryTable).Clauses(repeat).Create(values).Error; err != nil {
			return fmt.Errorf("queue webhook delivery: %w", err)
		}
	}
	return nil
}

func (repository *DeliveryRepository) ListRecent(ctx context.Context, endpointID string, limit int) ([]domain.Delivery, error) {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return nil, err
	}
	id, err := databaseid.Encode(db.Dialector.Name(), endpointID)
	if err != nil {
		return nil, ports.ErrNotFound
	}
	var records []deliveryRecord
	if err := db.Table(deliveryTable).Select(logColumns).Where("endpoint_id = ?", id).
		Order("created_at DESC, id DESC").Limit(limit).Find(&records).Error; err != nil {
		return nil, fmt.Errorf("list webhook deliveries: %w", err)
	}
	deliveries := make([]domain.Delivery, 0, len(records))
	for _, record := range records {
		deliveries = append(deliveries, record.delivery())
	}
	return deliveries, nil
}

func (repository *DeliveryRepository) ClaimDue(ctx context.Context, now, leaseUntil time.Time, limit int) ([]domain.Delivery, error) {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return nil, err
	}
	var candidates []deliveryRecord
	if err := db.Table(deliveryTable).Select(logColumns+", payload").
		Where("state = ? AND next_attempt_at <= ?", domain.DeliveryPending, now).
		Where("endpoint_id IN (SELECT id FROM webhook_endpoints WHERE enabled = ?)", true).
		Order("next_attempt_at, id").Limit(limit).Find(&candidates).Error; err != nil {
		return nil, fmt.Errorf("find due webhook deliveries: %w", err)
	}
	claimed := make([]domain.Delivery, 0, len(candidates))
	for _, candidate := range candidates {
		delivery := candidate.delivery()
		// Counting the attempt makes the claim: of two senders that read the same
		// row, only one still finds the old count.
		won, err := repository.update(ctx, delivery.ID, delivery.Attempts, map[string]any{
			"attempts": delivery.Attempts + 1, "next_attempt_at": leaseUntil, "updated_at": now,
		})
		if err != nil {
			return nil, err
		}
		if won {
			delivery.Attempts++
			claimed = append(claimed, delivery)
		}
	}
	return claimed, nil
}

func (repository *DeliveryRepository) Finish(ctx context.Context, delivery domain.Delivery) (bool, error) {
	values := map[string]any{
		"state": string(delivery.State), "last_status_code": nil, "last_failure": nil,
		"last_latency_ms": delivery.Last.Latency.Milliseconds(), "last_response": delivery.Last.ResponseBody,
		"last_attempt_at": delivery.Last.At, "updated_at": delivery.UpdatedAt,
	}
	if delivery.Last.StatusCode != 0 {
		values["last_status_code"] = delivery.Last.StatusCode
	}
	if delivery.Last.Failure != domain.FailureNone {
		values["last_failure"] = string(delivery.Last.Failure)
	}
	if delivery.State == domain.DeliveryPending {
		values["next_attempt_at"] = delivery.NextAttemptAt
	}
	return repository.update(ctx, delivery.ID, delivery.Attempts, values)
}

func (repository *DeliveryRepository) DeleteCreatedBefore(ctx context.Context, before time.Time) error {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return err
	}
	if err := db.Table(deliveryTable).Where("created_at < ?", before).Delete(nil).Error; err != nil {
		return fmt.Errorf("delete old webhook deliveries: %w", err)
	}
	return nil
}

// update changes a pending delivery only while attempts is unchanged, so a
// sender whose lease ran out cannot overwrite the result of the next one.
func (repository *DeliveryRepository) update(ctx context.Context, deliveryID string, attempts int, values map[string]any) (bool, error) {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return false, err
	}
	id, err := databaseid.Encode(db.Dialector.Name(), deliveryID)
	if err != nil {
		return false, fmt.Errorf("update webhook delivery: %w", err)
	}
	result := db.Table(deliveryTable).
		Where("id = ? AND state = ? AND attempts = ?", id, domain.DeliveryPending, attempts).Updates(values)
	if result.Error != nil {
		return false, fmt.Errorf("update webhook delivery: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}

func (record deliveryRecord) delivery() domain.Delivery {
	delivery := domain.Delivery{
		ID: record.ID.String(), EndpointID: record.EndpointID.String(), EventID: record.EventID.String(),
		EventType: record.EventType, Payload: []byte(record.Payload), State: domain.DeliveryState(record.State),
		Attempts: record.Attempts, NextAttemptAt: record.NextAttemptAt.UTC(),
		CreatedAt: record.CreatedAt.UTC(), UpdatedAt: record.UpdatedAt.UTC(),
	}
	if record.LastAttemptAt != nil {
		delivery.Last.At = record.LastAttemptAt.UTC()
	}
	if record.LastStatusCode != nil {
		delivery.Last.StatusCode = *record.LastStatusCode
	}
	if record.LastLatencyMS != nil {
		delivery.Last.Latency = time.Duration(*record.LastLatencyMS) * time.Millisecond
	}
	if record.LastFailure != nil {
		delivery.Last.Failure = domain.Failure(*record.LastFailure)
	}
	if record.LastResponse != nil {
		delivery.Last.ResponseBody = *record.LastResponse
	}
	return delivery
}

var _ ports.DeliveryRepository = (*DeliveryRepository)(nil)
