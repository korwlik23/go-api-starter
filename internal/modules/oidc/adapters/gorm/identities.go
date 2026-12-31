package gorm

import (
	"context"
	"errors"
	"fmt"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	gormdb "gorm.io/gorm"
)

type Identities struct{ connections database.ConnectionProvider }

type identityRecord struct {
	ID          databaseid.ID `gorm:"column:id"`
	UserID      databaseid.ID `gorm:"column:user_id"`
	Provider    string        `gorm:"column:provider"`
	Issuer      string        `gorm:"column:issuer"`
	Subject     string        `gorm:"column:subject"`
	CreatedAt   time.Time     `gorm:"column:created_at"`
	LastLoginAt *time.Time    `gorm:"column:last_login_at"`
}

func (identityRecord) TableName() string { return "oidc_identities" }

func NewIdentities(connections database.ConnectionProvider) (*Identities, error) {
	if connections == nil {
		return nil, ErrInvalidRepository
	}
	return &Identities{connections: connections}, nil
}

func (identities *Identities) Find(ctx context.Context, issuer, subject string) (domain.Identity, error) {
	db, err := identities.connections.Connection(ctx)
	if err != nil {
		return domain.Identity{}, err
	}
	return first(db.Where("issuer = ? AND subject = ?", issuer, subject))
}

func (identities *Identities) ListForUser(ctx context.Context, userID string) ([]domain.Identity, error) {
	db, err := identities.connections.Connection(ctx)
	if err != nil {
		return nil, err
	}
	user, err := databaseid.Encode(db.Dialector.Name(), userID)
	if err != nil {
		return nil, ports.ErrUnknownUser
	}
	var records []identityRecord
	if err := db.Where("user_id = ?", user).Order("provider").Limit(100).Find(&records).Error; err != nil {
		return nil, fmt.Errorf("list oidc identities: %w", err)
	}
	result := make([]domain.Identity, 0, len(records))
	for _, record := range records {
		result = append(result, record.identity())
	}
	return result, nil
}

func (identities *Identities) Create(ctx context.Context, identity domain.Identity) error {
	db, err := identities.connections.Connection(ctx)
	if err != nil {
		return err
	}
	dialect := db.Dialector.Name()
	id, idErr := databaseid.Encode(dialect, identity.ID)
	user, userErr := databaseid.Encode(dialect, identity.UserID)
	if err := errors.Join(idErr, userErr); err != nil {
		return err
	}
	err = db.Table("oidc_identities").Create(map[string]any{
		"id": id, "user_id": user, "provider": identity.Provider, "issuer": identity.Issuer,
		"subject": identity.Subject, "created_at": identity.CreatedAt, "last_login_at": nil,
	}).Error
	if isDuplicateKey(err) {
		return ports.ErrAlreadyLinked
	}
	if err != nil {
		return fmt.Errorf("create oidc identity: %w", err)
	}
	return nil
}

func (identities *Identities) Delete(ctx context.Context, userID, id string) (domain.Identity, error) {
	db, err := identities.connections.Connection(ctx)
	if err != nil {
		return domain.Identity{}, err
	}
	dialect := db.Dialector.Name()
	encodedID, idErr := databaseid.Encode(dialect, id)
	user, userErr := databaseid.Encode(dialect, userID)
	if errors.Join(idErr, userErr) != nil {
		return domain.Identity{}, ports.ErrNotFound
	}
	identity, err := first(db.Where("id = ? AND user_id = ?", encodedID, user))
	if err != nil {
		return domain.Identity{}, err
	}
	deleted := db.Exec("DELETE FROM oidc_identities WHERE id = ? AND user_id = ?", encodedID, user)
	if deleted.Error != nil {
		return domain.Identity{}, fmt.Errorf("delete oidc identity: %w", deleted.Error)
	}
	if deleted.RowsAffected != 1 {
		return domain.Identity{}, ports.ErrNotFound
	}
	return identity, nil
}

func (identities *Identities) TouchLogin(ctx context.Context, id string, at time.Time) error {
	db, err := identities.connections.Connection(ctx)
	if err != nil {
		return err
	}
	encoded, err := databaseid.Encode(db.Dialector.Name(), id)
	if err != nil {
		return ports.ErrNotFound
	}
	if err := db.Model(&identityRecord{}).Where("id = ?", encoded).Update("last_login_at", at).Error; err != nil {
		return fmt.Errorf("touch oidc identity: %w", err)
	}
	return nil
}

func first(query *gormdb.DB) (domain.Identity, error) {
	var record identityRecord
	err := query.Take(&record).Error
	if errors.Is(err, gormdb.ErrRecordNotFound) {
		return domain.Identity{}, ports.ErrNotFound
	}
	if err != nil {
		return domain.Identity{}, fmt.Errorf("find oidc identity: %w", err)
	}
	return record.identity(), nil
}

func (record identityRecord) identity() domain.Identity {
	identity := domain.Identity{
		ID: record.ID.String(), UserID: record.UserID.String(), Provider: record.Provider,
		Issuer: record.Issuer, Subject: record.Subject, CreatedAt: record.CreatedAt.UTC(),
	}
	if record.LastLoginAt != nil {
		last := record.LastLoginAt.UTC()
		identity.LastLoginAt = &last
	}
	return identity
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

var _ ports.Identities = (*Identities)(nil)
