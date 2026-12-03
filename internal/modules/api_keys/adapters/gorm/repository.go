package gorm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	gormdb "gorm.io/gorm"
)

var ErrInvalidRepository = errors.New("api_keys: invalid repository")

// lastUsedGranularity keeps last_used_at writes to one per key per minute.
const lastUsedGranularity = time.Minute

type Repository struct{ connections database.ConnectionProvider }

type keyRecord struct {
	ID          databaseid.ID `gorm:"column:id"`
	AccountID   databaseid.ID `gorm:"column:account_id"`
	OwnerUserID databaseid.ID `gorm:"column:owner_user_id"`
	Name        string        `gorm:"column:name"`
	Prefix      string        `gorm:"column:prefix"`
	SecretHash  []byte        `gorm:"column:secret_hash"`
	Scopes      string        `gorm:"column:scopes"`
	ExpiresAt   *time.Time    `gorm:"column:expires_at"`
	RevokedAt   *time.Time    `gorm:"column:revoked_at"`
	LastUsedAt  *time.Time    `gorm:"column:last_used_at"`
	CreatedAt   time.Time     `gorm:"column:created_at"`
}

func (keyRecord) TableName() string { return "api_keys" }

func NewRepository(db *gormdb.DB) (*Repository, error) {
	if db == nil {
		return nil, ErrInvalidRepository
	}
	return &Repository{connections: plainConnection{db: db}}, nil
}

// NewRepositoryWithDependencies joins the shared transaction boundary, so a
// key and its audit event are written together.
func NewRepositoryWithDependencies(connections database.ConnectionProvider) (*Repository, error) {
	if connections == nil {
		return nil, ErrInvalidRepository
	}
	return &Repository{connections: connections}, nil
}

type plainConnection struct{ db *gormdb.DB }

func (connection plainConnection) Connection(ctx context.Context) (*gormdb.DB, error) {
	return connection.db.WithContext(ctx), nil
}

func (repository *Repository) connection(ctx context.Context) (*gormdb.DB, error) {
	if repository == nil || repository.connections == nil || ctx == nil {
		return nil, ErrInvalidRepository
	}
	return repository.connections.Connection(ctx)
}

func (repository *Repository) Create(ctx context.Context, key domain.APIKey) error {
	db, err := repository.connection(ctx)
	if err != nil {
		return err
	}
	dialect := db.Dialector.Name()
	ids, err := encodeIDs(dialect, key.ID, key.AccountID, key.OwnerUserID)
	if err != nil {
		return err
	}
	err = db.Table("api_keys").Create(map[string]any{
		"id": ids[0], "account_id": ids[1], "owner_user_id": ids[2],
		"name": key.Name, "prefix": key.Prefix, "secret_hash": key.SecretHash[:],
		"scopes": strings.Join(key.Scopes, ","), "expires_at": key.ExpiresAt,
		"revoked_at": nil, "last_used_at": nil, "created_at": key.CreatedAt,
	}).Error
	if isDuplicateKey(err) {
		return ports.ErrPrefixTaken
	}
	if err != nil {
		return fmt.Errorf("create api key: %w", err)
	}
	return nil
}

func (repository *Repository) ListForOwner(ctx context.Context, accountID string, ownerUserID string) ([]domain.APIKey, error) {
	db, err := repository.connection(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := encodeIDs(db.Dialector.Name(), accountID, ownerUserID)
	if err != nil {
		return nil, err
	}
	var records []keyRecord
	if err := db.Where("account_id = ? AND owner_user_id = ?", ids[0], ids[1]).
		Order("created_at DESC, id DESC").Limit(200).Find(&records).Error; err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	keys := make([]domain.APIKey, 0, len(records))
	for _, record := range records {
		key, err := fromRecord(record)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, nil
}

func (repository *Repository) FindForOwner(ctx context.Context, accountID string, ownerUserID string, id string) (domain.APIKey, error) {
	db, err := repository.connection(ctx)
	if err != nil {
		return domain.APIKey{}, err
	}
	ids, err := encodeIDs(db.Dialector.Name(), id, accountID, ownerUserID)
	if err != nil {
		return domain.APIKey{}, ports.ErrNotFound
	}
	return first(db.Where("id = ? AND account_id = ? AND owner_user_id = ?", ids[0], ids[1], ids[2]))
}

func (repository *Repository) Revoke(ctx context.Context, accountID string, ownerUserID string, id string, at time.Time) (domain.APIKey, error) {
	db, err := repository.connection(ctx)
	if err != nil {
		return domain.APIKey{}, err
	}
	ids, err := encodeIDs(db.Dialector.Name(), id, accountID, ownerUserID)
	if err != nil {
		return domain.APIKey{}, ports.ErrNotFound
	}
	scoped := func() *gormdb.DB {
		return db.Model(&keyRecord{}).Where("id = ? AND account_id = ? AND owner_user_id = ?", ids[0], ids[1], ids[2])
	}
	if err := scoped().Where("revoked_at IS NULL").Update("revoked_at", at).Error; err != nil {
		return domain.APIKey{}, fmt.Errorf("revoke api key: %w", err)
	}
	return first(scoped())
}

func (repository *Repository) FindByPrefix(ctx context.Context, prefix string) (domain.APIKey, error) {
	db, err := repository.connection(ctx)
	if err != nil {
		return domain.APIKey{}, err
	}
	return first(db.Where("prefix = ?", prefix))
}

func (repository *Repository) TouchLastUsed(ctx context.Context, id string, at time.Time) error {
	db, err := repository.connection(ctx)
	if err != nil {
		return err
	}
	encoded, err := databaseid.Encode(db.Dialector.Name(), id)
	if err != nil {
		return ports.ErrNotFound
	}
	err = db.Model(&keyRecord{}).
		Where("id = ? AND (last_used_at IS NULL OR last_used_at <= ?)", encoded, at.Add(-lastUsedGranularity)).
		Update("last_used_at", at).Error
	if err != nil {
		return fmt.Errorf("touch api key: %w", err)
	}
	return nil
}

func first(query *gormdb.DB) (domain.APIKey, error) {
	var record keyRecord
	if err := query.Take(&record).Error; err != nil {
		if errors.Is(err, gormdb.ErrRecordNotFound) {
			return domain.APIKey{}, ports.ErrNotFound
		}
		return domain.APIKey{}, fmt.Errorf("find api key: %w", err)
	}
	return fromRecord(record)
}

// fromRecord rebuilds a key without re-running creation rules (a stored key
// may be expired), but still rejects rows that could not have been written.
func fromRecord(record keyRecord) (domain.APIKey, error) {
	var hash [32]byte
	if len(record.SecretHash) != len(hash) {
		return domain.APIKey{}, domain.ErrInvalidKey
	}
	copy(hash[:], record.SecretHash)
	scopes, err := domain.NormalizeScopes(strings.Split(record.Scopes, ","))
	if err != nil {
		return domain.APIKey{}, err
	}
	return domain.APIKey{
		ID: record.ID.String(), AccountID: record.AccountID.String(), OwnerUserID: record.OwnerUserID.String(),
		Name: record.Name, Prefix: record.Prefix, SecretHash: hash, Scopes: scopes,
		ExpiresAt: utc(record.ExpiresAt), RevokedAt: utc(record.RevokedAt), LastUsedAt: utc(record.LastUsedAt),
		CreatedAt: record.CreatedAt.UTC(),
	}, nil
}

func utc(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	converted := value.UTC()
	return &converted
}

func encodeIDs(dialect string, values ...string) ([]any, error) {
	encoded := make([]any, 0, len(values))
	for _, value := range values {
		id, err := databaseid.Encode(dialect, value)
		if err != nil {
			return nil, err
		}
		encoded = append(encoded, id)
	}
	return encoded, nil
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
