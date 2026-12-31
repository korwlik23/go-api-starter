package gorm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	gormdb "gorm.io/gorm"
)

const endpointTable = "webhook_endpoints"

var ErrInvalidRepository = errors.New("webhooks: invalid repository")

type EndpointRepository struct{ connections database.ConnectionProvider }

type endpointRecord struct {
	ID                  databaseid.ID `gorm:"column:id"`
	URL                 string        `gorm:"column:url"`
	Description         string        `gorm:"column:description"`
	EventTypes          []byte        `gorm:"column:event_types"`
	Enabled             bool          `gorm:"column:enabled"`
	SecretKeyVersion    int64         `gorm:"column:secret_key_version"`
	SecretNonce         []byte        `gorm:"column:secret_nonce"`
	SecretCiphertext    []byte        `gorm:"column:secret_ciphertext"`
	ConsecutiveFailures int           `gorm:"column:consecutive_failures"`
	AutoDisabledAt      *time.Time    `gorm:"column:auto_disabled_at"`
	Version             int64         `gorm:"column:version"`
	CreatedAt           time.Time     `gorm:"column:created_at"`
	UpdatedAt           time.Time     `gorm:"column:updated_at"`
}

// NewEndpointRepository joins the shared transaction boundary, so a change and
// its audit event are written together.
func NewEndpointRepository(connections database.ConnectionProvider) (*EndpointRepository, error) {
	if connections == nil {
		return nil, ErrInvalidRepository
	}
	return &EndpointRepository{connections: connections}, nil
}

func (repository *EndpointRepository) List(ctx context.Context) ([]domain.Endpoint, error) {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return nil, err
	}
	var records []endpointRecord
	if err := db.Table(endpointTable).Order("created_at, id").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("list webhook endpoints: %w", err)
	}
	endpoints := make([]domain.Endpoint, 0, len(records))
	for _, record := range records {
		endpoint, err := record.endpoint()
		if err != nil {
			return nil, err
		}
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, nil
}

func (repository *EndpointRepository) Find(ctx context.Context, id string) (domain.Endpoint, error) {
	db, err := repository.byID(ctx, id)
	if err != nil {
		return domain.Endpoint{}, err
	}
	var record endpointRecord
	err = db.Take(&record).Error
	if errors.Is(err, gormdb.ErrRecordNotFound) {
		return domain.Endpoint{}, ports.ErrNotFound
	}
	if err != nil {
		return domain.Endpoint{}, fmt.Errorf("find webhook endpoint: %w", err)
	}
	return record.endpoint()
}

func (repository *EndpointRepository) Create(ctx context.Context, endpoint domain.Endpoint) error {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return err
	}
	values, err := endpointValues(endpoint)
	if err != nil {
		return err
	}
	if values["id"], err = databaseid.Encode(db.Dialector.Name(), endpoint.ID); err != nil {
		return domain.ErrInvalidEndpoint
	}
	values["created_at"] = endpoint.CreatedAt
	if err := db.Table(endpointTable).Create(values).Error; err != nil {
		return fmt.Errorf("create webhook endpoint: %w", err)
	}
	return nil
}

func (repository *EndpointRepository) Update(ctx context.Context, endpoint domain.Endpoint, expectedVersion int64) error {
	db, err := repository.byID(ctx, endpoint.ID)
	if err != nil {
		return err
	}
	values, err := endpointValues(endpoint)
	if err != nil {
		return err
	}
	result := db.Where("version = ?", expectedVersion).Updates(values)
	if result.Error != nil {
		return fmt.Errorf("update webhook endpoint: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return domain.ErrVersionConflict
	}
	return nil
}

func (repository *EndpointRepository) Delete(ctx context.Context, id string) error {
	db, err := repository.byID(ctx, id)
	if err != nil {
		return err
	}
	result := db.Delete(nil)
	if result.Error != nil {
		return fmt.Errorf("delete webhook endpoint: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ports.ErrNotFound
	}
	return nil
}

func (repository *EndpointRepository) RecordSuccess(ctx context.Context, id string) error {
	db, err := repository.byID(ctx, id)
	if err != nil {
		return err
	}
	if err := db.Where("consecutive_failures > 0").Update("consecutive_failures", 0).Error; err != nil {
		return fmt.Errorf("record webhook success: %w", err)
	}
	return nil
}

func (repository *EndpointRepository) RecordGivenUp(ctx context.Context, id string, limit int, at time.Time) (bool, error) {
	db, err := repository.byID(ctx, id)
	if err != nil {
		return false, err
	}
	if err := db.Update("consecutive_failures", gormdb.Expr("consecutive_failures + 1")).Error; err != nil {
		return false, fmt.Errorf("record webhook failure: %w", err)
	}
	if db, err = repository.byID(ctx, id); err != nil {
		return false, err
	}
	result := db.Where("enabled = ? AND consecutive_failures >= ?", true, limit).Updates(map[string]any{
		"enabled": false, "auto_disabled_at": at, "updated_at": at, "version": gormdb.Expr("version + 1"),
	})
	if result.Error != nil {
		return false, fmt.Errorf("disable webhook endpoint: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}

func (repository *EndpointRepository) byID(ctx context.Context, id string) (*gormdb.DB, error) {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return nil, err
	}
	encoded, err := databaseid.Encode(db.Dialector.Name(), id)
	if err != nil {
		return nil, ports.ErrNotFound
	}
	return db.Table(endpointTable).Where("id = ?", encoded), nil
}

func endpointValues(endpoint domain.Endpoint) (map[string]any, error) {
	eventTypes, err := json.Marshal(endpoint.Events)
	if err != nil {
		return nil, domain.ErrInvalidEndpoint
	}
	return map[string]any{
		"url": endpoint.URL, "description": endpoint.Description, "event_types": string(eventTypes), "enabled": endpoint.Enabled,
		"secret_key_version": endpoint.Secret.KeyVersion, "secret_nonce": endpoint.Secret.Nonce,
		"secret_ciphertext":    endpoint.Secret.Ciphertext,
		"consecutive_failures": endpoint.ConsecutiveFailures, "auto_disabled_at": endpoint.AutoDisabledAt,
		"version": endpoint.Version, "updated_at": endpoint.UpdatedAt,
	}, nil
}

func (record endpointRecord) endpoint() (domain.Endpoint, error) {
	endpoint := domain.Endpoint{
		ID:     record.ID.String(),
		Values: domain.Values{URL: record.URL, Description: record.Description, Enabled: record.Enabled},
		Secret: domain.SealedSecret{
			KeyVersion: record.SecretKeyVersion, Nonce: record.SecretNonce, Ciphertext: record.SecretCiphertext,
		},
		ConsecutiveFailures: record.ConsecutiveFailures, Version: record.Version,
		CreatedAt: record.CreatedAt.UTC(), UpdatedAt: record.UpdatedAt.UTC(),
	}
	if record.AutoDisabledAt != nil {
		at := record.AutoDisabledAt.UTC()
		endpoint.AutoDisabledAt = &at
	}
	if err := json.Unmarshal(record.EventTypes, &endpoint.Events); err != nil {
		return domain.Endpoint{}, fmt.Errorf("decode webhook endpoint %s: %w", endpoint.ID, err)
	}
	return endpoint, nil
}

var _ ports.EndpointRepository = (*EndpointRepository)(nil)
