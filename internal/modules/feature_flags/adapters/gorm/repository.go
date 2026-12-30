package gorm

import (
	"context"
	"errors"
	"fmt"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	gormdb "gorm.io/gorm"
)

var ErrInvalidRepository = errors.New("feature_flags: invalid repository")

type Repository struct{ connections database.ConnectionProvider }

type flagRecord struct {
	Key               string    `gorm:"column:flag_key;primaryKey"`
	Description       string    `gorm:"column:description"`
	Enabled           bool      `gorm:"column:enabled"`
	RolloutPercentage int       `gorm:"column:rollout_percentage"`
	Public            bool      `gorm:"column:is_public"`
	Version           int64     `gorm:"column:version"`
	CreatedAt         time.Time `gorm:"column:created_at"`
	UpdatedAt         time.Time `gorm:"column:updated_at"`
}

func (flagRecord) TableName() string { return "feature_flags" }

// NewRepository joins the shared transaction boundary, so a change and its
// audit event are written together.
func NewRepository(connections database.ConnectionProvider) (*Repository, error) {
	if connections == nil {
		return nil, ErrInvalidRepository
	}
	return &Repository{connections: connections}, nil
}

func (repository *Repository) List(ctx context.Context) ([]domain.Flag, error) {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return nil, err
	}
	var records []flagRecord
	if err := db.Order("flag_key").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("list feature flags: %w", err)
	}
	flags := make([]domain.Flag, 0, len(records))
	for _, record := range records {
		flags = append(flags, fromRecord(record))
	}
	return flags, nil
}

func (repository *Repository) Find(ctx context.Context, key string) (domain.Flag, error) {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return domain.Flag{}, err
	}
	var record flagRecord
	err = db.Where("flag_key = ?", key).Take(&record).Error
	if errors.Is(err, gormdb.ErrRecordNotFound) {
		return domain.Flag{}, ports.ErrNotFound
	}
	if err != nil {
		return domain.Flag{}, fmt.Errorf("find feature flag: %w", err)
	}
	return fromRecord(record), nil
}

func (repository *Repository) Create(ctx context.Context, flag domain.Flag) error {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return err
	}
	err = db.Create(&flagRecord{
		Key: flag.Key, Description: flag.Description, Enabled: flag.Enabled,
		RolloutPercentage: flag.RolloutPercentage, Public: flag.Public, Version: flag.Version,
		CreatedAt: flag.UpdatedAt, UpdatedAt: flag.UpdatedAt,
	}).Error
	if isDuplicateKey(err) {
		return ports.ErrKeyTaken
	}
	if err != nil {
		return fmt.Errorf("create feature flag: %w", err)
	}
	return nil
}

func (repository *Repository) Update(ctx context.Context, flag domain.Flag, expectedVersion int64) error {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return err
	}
	// A map, not the struct: gorm skips zero values in structs, so turning a
	// flag off would not be saved.
	result := db.Model(&flagRecord{}).
		Where("flag_key = ? AND version = ?", flag.Key, expectedVersion).
		Updates(map[string]any{
			"description": flag.Description, "enabled": flag.Enabled,
			"rollout_percentage": flag.RolloutPercentage, "is_public": flag.Public,
			"version": flag.Version, "updated_at": flag.UpdatedAt,
		})
	if result.Error != nil {
		return fmt.Errorf("update feature flag: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return domain.ErrVersionConflict
	}
	return nil
}

func (repository *Repository) Delete(ctx context.Context, key string) error {
	db, err := repository.connections.Connection(ctx)
	if err != nil {
		return err
	}
	result := db.Where("flag_key = ?", key).Delete(&flagRecord{})
	if result.Error != nil {
		return fmt.Errorf("delete feature flag: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ports.ErrNotFound
	}
	return nil
}

func fromRecord(record flagRecord) domain.Flag {
	return domain.Flag{
		Key: record.Key, Description: record.Description, Enabled: record.Enabled,
		RolloutPercentage: record.RolloutPercentage, Public: record.Public,
		Version: record.Version, UpdatedAt: record.UpdatedAt.UTC(),
	}
}

func isDuplicateKey(err error) bool {
	if errors.Is(err, gormdb.ErrDuplicatedKey) {
		return true
	}
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && postgresError.Code == "23505" {
		return true
	}
	var mysqlError *mysqldriver.MySQLError
	return errors.As(err, &mysqlError) && mysqlError.Number == 1062
}

var _ ports.Repository = (*Repository)(nil)
