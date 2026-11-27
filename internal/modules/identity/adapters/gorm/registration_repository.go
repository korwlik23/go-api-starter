package gorm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	gormdb "gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrInvalidRegistrationRepository = errors.New("invalid registration repository")

type RegistrationRepository struct {
	connections database.ConnectionProvider
	dialect     string
}

type activationUserRecord struct {
	ID              databaseid.ID `gorm:"column:id"`
	NormalizedEmail string        `gorm:"column:normalized_email"`
	Status          string        `gorm:"column:status"`
	EmailVerifiedAt *time.Time    `gorm:"column:email_verified_at"`
}

type activationTokenRecord struct {
	ID             databaseid.ID `gorm:"column:id"`
	UserID         databaseid.ID `gorm:"column:user_id"`
	HashVersion    int16         `gorm:"column:hash_version"`
	HashKeyVersion int64         `gorm:"column:hash_key_version"`
	CreatedAt      time.Time     `gorm:"column:created_at"`
	ExpiresAt      time.Time     `gorm:"column:expires_at"`
}

func (activationTokenRecord) TableName() string { return "one_time_tokens" }

func NewRegistrationRepository(db *gormdb.DB) (*RegistrationRepository, error) {
	if db == nil || db.Dialector == nil {
		return nil, ErrInvalidRegistrationRepository
	}
	return NewRegistrationRepositoryWithDependencies(rootConnection{db: db}, db.Dialector.Name())
}

func NewRegistrationRepositoryWithDependencies(
	connections database.ConnectionProvider,
	dialect string,
) (*RegistrationRepository, error) {
	if connections == nil || (dialect != "postgres" && dialect != "mysql") {
		return nil, ErrInvalidRegistrationRepository
	}
	return &RegistrationRepository{connections: connections, dialect: dialect}, nil
}

func (repository *RegistrationRepository) CreateUnverifiedUser(
	ctx context.Context,
	command ports.CreateUnverifiedUserCommand,
) error {
	db, err := repository.connection(ctx)
	if err != nil || !validUnverifiedUserCommand(command) {
		return errOrInvalidRegistration(err)
	}
	userID, err := databaseid.Encode(repository.dialect, command.User.ID)
	if err != nil {
		return errOrInvalidRegistration(err)
	}
	tokenID, err := databaseid.Encode(repository.dialect, command.Token.ID)
	if err != nil {
		return errOrInvalidRegistration(err)
	}
	err = db.Transaction(func(tx *gormdb.DB) error {
		tx = tx.Session(&gormdb.Session{SkipDefaultTransaction: true})
		if createErr := tx.Table("users").Create(map[string]any{
			"id": userID, "normalized_email": command.User.Email,
			"status": string(command.User.Status), "authorization_version": int64(1),
			"email_verified_at": nil, "created_at": command.User.CreatedAt, "updated_at": command.User.UpdatedAt,
		}).Error; createErr != nil {
			return createErr
		}
		if createErr := tx.Table("user_profiles").Create(map[string]any{
			"user_id": userID, "display_name": command.Profile.DisplayName,
			"timezone": command.Profile.Timezone, "preferred_locale": command.Profile.PreferredLocale,
			"version": command.Profile.Version, "created_at": command.Profile.CreatedAt,
			"updated_at": command.Profile.UpdatedAt,
		}).Error; createErr != nil {
			return fmt.Errorf("create pending identity profile: %w", createErr)
		}
		if createErr := tx.Table("one_time_tokens").Create(oneTimeTokenValues(
			tokenID, userID, command.Token,
		)).Error; createErr != nil {
			return fmt.Errorf("create activation token: %w", createErr)
		}
		if createErr := createActivationDelivery(tx, tokenID, command.Delivery); createErr != nil {
			return fmt.Errorf("create activation delivery: %w", createErr)
		}
		return nil
	})
	if isDuplicateIdentityKey(err) {
		return ports.ErrActivationEmailConflict
	}
	if err != nil {
		return fmt.Errorf("create pending identity user: %w", err)
	}
	return nil
}

func (repository *RegistrationRepository) FindPendingUserByEmail(
	ctx context.Context,
	email string,
) (identitydomain.User, error) {
	db, err := repository.connection(ctx)
	if err != nil {
		return identitydomain.User{}, err
	}
	var record activationUserRecord
	err = db.Table("users").Select("id, normalized_email, status, email_verified_at").
		Where("normalized_email = ? AND status = ? AND email_verified_at IS NULL",
			identitydomain.NormalizeEmail(email), string(identitydomain.UserStatusActive)).
		First(&record).Error
	if errors.Is(err, gormdb.ErrRecordNotFound) {
		return identitydomain.User{}, ports.ErrActivationUserNotFound
	}
	if err != nil {
		return identitydomain.User{}, fmt.Errorf("find pending activation user: %w", err)
	}
	return identitydomain.User{
		ID: record.ID.String(), Email: record.NormalizedEmail,
		Status: identitydomain.UserStatus(record.Status),
	}, nil
}

func (repository *RegistrationRepository) IssueActivation(
	ctx context.Context,
	userID string,
	token identitydomain.OneTimeToken,
	delivery identitydomain.EncryptedTokenDelivery,
) error {
	db, err := repository.connection(ctx)
	if err != nil || !validActivationTokenAndDelivery(userID, token, delivery) {
		return errOrInvalidRegistration(err)
	}
	encodedUserID, err := databaseid.Encode(repository.dialect, userID)
	if err != nil {
		return ports.ErrActivationUserNotFound
	}
	var user activationUserRecord
	err = db.Clauses(clause.Locking{Strength: "UPDATE"}).Table("users").
		Select("id, normalized_email, status, email_verified_at").
		Where("id = ?", encodedUserID).First(&user).Error
	if errors.Is(err, gormdb.ErrRecordNotFound) {
		return ports.ErrActivationUserNotFound
	}
	if err != nil {
		return fmt.Errorf("lock pending activation user: %w", err)
	}
	if user.EmailVerifiedAt != nil || identitydomain.UserStatus(user.Status) != identitydomain.UserStatusActive {
		return ports.ErrActivationUserNotFound
	}
	if err := db.Model(&oneTimeTokenRecord{}).
		Where("user_id = ? AND purpose = ? AND consumed_at IS NULL AND revoked_at IS NULL AND expires_at > ?",
			encodedUserID, string(identitydomain.OneTimeTokenPurposeUserActivation), token.CreatedAt).
		Update("revoked_at", token.CreatedAt).Error; err != nil {
		return fmt.Errorf("revoke previous activation token: %w", err)
	}
	encodedTokenID, err := databaseid.Encode(repository.dialect, token.ID)
	if err != nil {
		return ErrInvalidRegistrationRepository
	}
	if err := db.Table("one_time_tokens").Create(oneTimeTokenValues(
		encodedTokenID, encodedUserID, token,
	)).Error; err != nil {
		return fmt.Errorf("store activation token: %w", err)
	}
	if err := createActivationDelivery(db, encodedTokenID, delivery); err != nil {
		return fmt.Errorf("store activation delivery: %w", err)
	}
	return nil
}

func (repository *RegistrationRepository) MarkActivationDelivered(
	ctx context.Context,
	tokenID string,
	deliveredAt time.Time,
) error {
	db, err := repository.connection(ctx)
	if err != nil || strings.TrimSpace(tokenID) == "" || deliveredAt.IsZero() {
		return errOrInvalidRegistration(err)
	}
	encodedTokenID, err := databaseid.Encode(repository.dialect, tokenID)
	if err != nil {
		return ports.ErrActivationTokenNotFound
	}
	result := db.Table("one_time_token_deliveries").
		Where("token_id = ? AND delivered_at IS NULL AND expires_at > ?", encodedTokenID, deliveredAt.UTC()).
		Update("delivered_at", deliveredAt.UTC())
	if result.Error != nil {
		return fmt.Errorf("mark activation delivered: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return ports.ErrActivationTokenNotFound
	}
	return nil
}

func (repository *RegistrationRepository) FindActivationToken(
	ctx context.Context,
	tokenID string,
) (ports.ActivationTokenMetadata, error) {
	db, err := repository.connection(ctx)
	if err != nil {
		return ports.ActivationTokenMetadata{}, err
	}
	encodedTokenID, err := databaseid.Encode(repository.dialect, tokenID)
	if err != nil {
		return ports.ActivationTokenMetadata{}, ports.ErrActivationTokenNotFound
	}
	var record activationTokenRecord
	err = db.Select("id, user_id, hash_version, hash_key_version, created_at, expires_at").
		Where("id = ? AND purpose = ?", encodedTokenID,
			string(identitydomain.OneTimeTokenPurposeUserActivation)).First(&record).Error
	if errors.Is(err, gormdb.ErrRecordNotFound) {
		return ports.ActivationTokenMetadata{}, ports.ErrActivationTokenNotFound
	}
	if err != nil {
		return ports.ActivationTokenMetadata{}, fmt.Errorf("find activation token: %w", err)
	}
	return ports.ActivationTokenMetadata{
		ID: record.ID.String(), UserID: record.UserID.String(),
		HashVersion: record.HashVersion, HashKeyVersion: record.HashKeyVersion,
		CreatedAt: record.CreatedAt, ExpiresAt: record.ExpiresAt,
	}, nil
}

func (repository *RegistrationRepository) CompleteActivation(
	ctx context.Context,
	command ports.CompleteActivationCommand,
) error {
	db, err := repository.connection(ctx)
	if err != nil || strings.TrimSpace(command.TokenID) == "" ||
		strings.TrimSpace(command.UserID) == "" || command.HashVersion < 1 ||
		strings.TrimSpace(command.NewPasswordHash) == "" || command.Now.IsZero() {
		return errOrInvalidRegistration(err)
	}
	encodedTokenID, err := databaseid.Encode(repository.dialect, command.TokenID)
	if err != nil {
		return ports.ErrActivationTokenNotFound
	}
	encodedUserID, err := databaseid.Encode(repository.dialect, command.UserID)
	if err != nil {
		return ports.ErrActivationTokenNotFound
	}
	now := command.Now.UTC()
	err = db.Transaction(func(tx *gormdb.DB) error {
		result := tx.Table("one_time_tokens").Where(
			"id = ? AND user_id = ? AND purpose = ? AND token_hash = ? AND hash_version = ? "+
				"AND consumed_at IS NULL AND revoked_at IS NULL AND created_at <= ? AND expires_at > ?",
			encodedTokenID, encodedUserID, string(identitydomain.OneTimeTokenPurposeUserActivation),
			command.CandidateHash[:], command.HashVersion, now, now,
		).Update("consumed_at", now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ports.ErrActivationTokenConflict
		}
		result = tx.Table("users").Where("id = ? AND email_verified_at IS NULL", encodedUserID).
			Updates(map[string]any{
				"email_verified_at": now, "authorization_version": gormdb.Expr("authorization_version + ?", 1),
				"updated_at": now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ports.ErrActivationTokenConflict
		}
		if err := tx.Table("password_credentials").Create(map[string]any{
			"user_id": encodedUserID, "password_hash": command.NewPasswordHash, "changed_at": now,
		}).Error; err != nil {
			return err
		}
		return nil
	})
	if errors.Is(err, ports.ErrActivationTokenConflict) {
		return err
	}
	if err != nil {
		return fmt.Errorf("complete email activation: %w", err)
	}
	return nil
}

func (repository *RegistrationRepository) connection(ctx context.Context) (*gormdb.DB, error) {
	if repository == nil || repository.connections == nil || ctx == nil {
		return nil, ErrInvalidRegistrationRepository
	}
	db, err := repository.connections.Connection(ctx)
	if err != nil || db == nil {
		return nil, errOrInvalidRegistration(err)
	}
	return db, nil
}

func validUnverifiedUserCommand(command ports.CreateUnverifiedUserCommand) bool {
	return strings.TrimSpace(command.User.ID) != "" &&
		command.User.Email != "" && command.User.Email == identitydomain.NormalizeEmail(command.User.Email) &&
		command.User.Status == identitydomain.UserStatusActive && command.User.AuthorizationVersion == 1 &&
		!command.User.CreatedAt.IsZero() && command.User.CreatedAt.Equal(command.User.UpdatedAt) &&
		command.Profile.UserID == command.User.ID && command.Profile.Version == 1 &&
		!command.Profile.CreatedAt.IsZero() && command.Profile.CreatedAt.Equal(command.Profile.UpdatedAt) &&
		utf8LengthAtMost(command.Profile.DisplayName, 128) && utf8LengthAtMost(command.Profile.Timezone, 64) &&
		utf8LengthAtMost(command.Profile.PreferredLocale, 32) &&
		validActivationTokenAndDelivery(command.User.ID, command.Token, command.Delivery)
}

func validActivationTokenAndDelivery(
	userID string,
	token identitydomain.OneTimeToken,
	delivery identitydomain.EncryptedTokenDelivery,
) bool {
	return strings.TrimSpace(userID) != "" && token.ID != "" && token.UserID == userID &&
		token.Purpose == identitydomain.OneTimeTokenPurposeUserActivation && token.HashVersion > 0 &&
		token.HashKeyVersion > 0 && token.ExpiresAt.After(token.CreatedAt) &&
		delivery.TokenID == token.ID && delivery.KeyVersion > 0 && len(delivery.Nonce) == 12 &&
		len(delivery.Ciphertext) >= 17 && delivery.ExpiresAt.Equal(token.ExpiresAt) &&
		delivery.CreatedAt.Equal(token.CreatedAt)
}

func createActivationDelivery(
	db *gormdb.DB,
	tokenID any,
	delivery identitydomain.EncryptedTokenDelivery,
) error {
	return db.Table("one_time_token_deliveries").Create(map[string]any{
		"token_id": tokenID, "envelope_version": int16(1), "key_version": delivery.KeyVersion,
		"nonce":      append([]byte(nil), delivery.Nonce...),
		"ciphertext": append([]byte(nil), delivery.Ciphertext...),
		"expires_at": delivery.ExpiresAt, "delivered_at": nil, "created_at": delivery.CreatedAt,
	}).Error
}

func isDuplicateIdentityKey(err error) bool {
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

func errOrInvalidRegistration(err error) error {
	if err != nil {
		return err
	}
	return ErrInvalidRegistrationRepository
}

func utf8LengthAtMost(value string, maximum int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= maximum
}

var _ ports.RegistrationRepository = (*RegistrationRepository)(nil)
