package gorm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	gormdb "gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type adminLifecycleUserRecord struct {
	ID                   databaseid.ID `gorm:"column:id"`
	NormalizedEmail      string        `gorm:"column:normalized_email"`
	Status               string        `gorm:"column:status"`
	AuthorizationVersion int64         `gorm:"column:authorization_version"`
	EmailVerifiedAt      *time.Time    `gorm:"column:email_verified_at"`
	CreatedAt            time.Time     `gorm:"column:created_at"`
	UpdatedAt            time.Time     `gorm:"column:updated_at"`
}

func (repository *AdminUserCommandRepository) UpdateAdminUser(
	ctx context.Context,
	command ports.UpdateAdminUserCommand,
) (identitydomain.User, identitydomain.Profile, error) {
	db, err := repository.connection(ctx)
	if err != nil || !validAdminUserUpdateCommand(command) {
		return identitydomain.User{}, identitydomain.Profile{}, errOrInvalidAdminUser(err)
	}
	encodedID, err := databaseid.Encode(repository.dialect, strings.TrimSpace(command.UserID))
	if err != nil {
		return identitydomain.User{}, identitydomain.Profile{}, ports.ErrUserNotFound
	}
	var current adminLifecycleUserRecord
	if err := db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Table("users").
		Select("id, normalized_email, status, authorization_version, created_at, updated_at").
		Where("id = ?", encodedID).First(&current).Error; errors.Is(err, gormdb.ErrRecordNotFound) {
		return identitydomain.User{}, identitydomain.Profile{}, ports.ErrUserNotFound
	} else if err != nil {
		return identitydomain.User{}, identitydomain.Profile{}, fmt.Errorf("lock admin user: %w", err)
	}
	if current.AuthorizationVersion != command.ExpectedAuthorizationVersion {
		return identitydomain.User{}, identitydomain.Profile{}, ports.ErrAdminUserConflict
	}
	var currentProfile profileRecord
	if err := db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ?", encodedID).First(&currentProfile).Error; errors.Is(err, gormdb.ErrRecordNotFound) {
		return identitydomain.User{}, identitydomain.Profile{}, ports.ErrInvalidAdminUserQuery
	} else if err != nil {
		return identitydomain.User{}, identitydomain.Profile{}, fmt.Errorf("lock admin user profile: %w", err)
	}
	profile := profileFromRecord(currentProfile)
	if profile.Version != command.ExpectedProfileVersion || profile.UserID != command.UserID {
		return identitydomain.User{}, identitydomain.Profile{}, ports.ErrAdminUserConflict
	}
	profileUpdate := db.WithContext(ctx).Table("user_profiles").
		Where("user_id = ? AND version = ?", encodedID, command.ExpectedProfileVersion).
		Updates(map[string]any{
			"display_name": command.Profile.DisplayName, "timezone": command.Profile.Timezone,
			"preferred_locale": command.Profile.PreferredLocale,
			"version":          command.Profile.Version, "updated_at": command.Profile.UpdatedAt,
		})
	if profileUpdate.Error != nil {
		return identitydomain.User{}, identitydomain.Profile{}, fmt.Errorf("update admin user profile: %w", profileUpdate.Error)
	}
	if profileUpdate.RowsAffected != 1 {
		return identitydomain.User{}, identitydomain.Profile{}, ports.ErrAdminUserConflict
	}
	user := identitydomain.User{
		ID: current.ID.String(), Email: current.NormalizedEmail,
		Status:               identitydomain.UserStatus(current.Status),
		AuthorizationVersion: current.AuthorizationVersion,
		CreatedAt:            current.CreatedAt, UpdatedAt: current.UpdatedAt,
	}
	if user.ID == "" || !validUserStatus(user.Status) || user.AuthorizationVersion < 1 ||
		user.CreatedAt.IsZero() || user.UpdatedAt.IsZero() {
		return identitydomain.User{}, identitydomain.Profile{}, ports.ErrInvalidAdminUserQuery
	}
	if user.Status != command.Status {
		userUpdate := db.WithContext(ctx).Table("users").
			Where("id = ? AND authorization_version = ?", encodedID, command.ExpectedAuthorizationVersion).
			Updates(map[string]any{
				"status":                string(command.Status),
				"authorization_version": command.ExpectedAuthorizationVersion + 1,
				"updated_at":            command.Now,
			})
		if userUpdate.Error != nil {
			return identitydomain.User{}, identitydomain.Profile{}, fmt.Errorf("update admin user: %w", userUpdate.Error)
		}
		if userUpdate.RowsAffected != 1 {
			return identitydomain.User{}, identitydomain.Profile{}, ports.ErrAdminUserConflict
		}
		if err := db.WithContext(ctx).Table("sessions").
			Where("user_id = ? AND revoked_at IS NULL", encodedID).Update("revoked_at", command.Now).Error; err != nil {
			return identitydomain.User{}, identitydomain.Profile{}, fmt.Errorf("revoke admin user sessions: %w", err)
		}
		user.Status = command.Status
		user.AuthorizationVersion++
		user.UpdatedAt = command.Now
	}
	profile = command.Profile
	return user, profile, nil
}

func (repository *AdminUserCommandRepository) IssueAdminPasswordReset(
	ctx context.Context,
	command ports.IssueAdminPasswordResetCommand,
) error {
	db, err := repository.connection(ctx)
	if err != nil || !validAdminPasswordResetCommand(command) {
		return errOrInvalidAdminUser(err)
	}
	encodedUserID, err := databaseid.Encode(repository.dialect, strings.TrimSpace(command.UserID))
	if err != nil {
		return ports.ErrUserNotFound
	}
	var current adminLifecycleUserRecord
	if err := db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Table("users").
		Select("id, normalized_email, status, authorization_version, email_verified_at, created_at, updated_at").
		Where("id = ?", encodedUserID).First(&current).Error; errors.Is(err, gormdb.ErrRecordNotFound) {
		return ports.ErrUserNotFound
	} else if err != nil {
		return fmt.Errorf("lock admin password reset user: %w", err)
	}
	if current.AuthorizationVersion != command.ExpectedAuthorizationVersion {
		return ports.ErrAdminUserConflict
	}
	if current.EmailVerifiedAt == nil || identitydomain.UserStatus(current.Status) != identitydomain.UserStatusActive {
		return ports.ErrAdminUserPasswordResetNotAllowed
	}
	encodedTokenID, err := databaseid.Encode(repository.dialect, command.Token.ID)
	if err != nil {
		return ErrInvalidAdminUserRepository
	}
	if err := db.WithContext(ctx).Table("one_time_tokens").
		Where("user_id = ? AND purpose = ? AND consumed_at IS NULL AND revoked_at IS NULL AND expires_at > ?",
			encodedUserID, string(identitydomain.OneTimeTokenPurposePasswordReset), command.Now).
		Update("revoked_at", command.Now).Error; err != nil {
		return fmt.Errorf("revoke previous admin password reset tokens: %w", err)
	}
	if err := db.WithContext(ctx).Table("one_time_tokens").Create(oneTimeTokenValues(
		encodedTokenID, encodedUserID, command.Token,
	)).Error; err != nil {
		return fmt.Errorf("store admin password reset token: %w", err)
	}
	if err := createActivationDelivery(db.WithContext(ctx), encodedTokenID, command.Delivery); err != nil {
		return fmt.Errorf("store admin password reset delivery: %w", err)
	}
	userUpdate := db.WithContext(ctx).Table("users").
		Where("id = ? AND authorization_version = ?", encodedUserID, command.ExpectedAuthorizationVersion).
		Updates(map[string]any{
			"authorization_version": command.ExpectedAuthorizationVersion + 1,
			"updated_at":            command.Now,
		})
	if userUpdate.Error != nil {
		return fmt.Errorf("invalidate admin user sessions: %w", userUpdate.Error)
	}
	if userUpdate.RowsAffected != 1 {
		return ports.ErrAdminUserConflict
	}
	if err := db.WithContext(ctx).Table("sessions").
		Where("user_id = ? AND revoked_at IS NULL", encodedUserID).Update("revoked_at", command.Now).Error; err != nil {
		return fmt.Errorf("revoke admin user sessions: %w", err)
	}
	return nil
}

func validAdminUserUpdateCommand(command ports.UpdateAdminUserCommand) bool {
	return strings.TrimSpace(command.UserID) != "" && command.ExpectedAuthorizationVersion > 0 &&
		command.ExpectedProfileVersion > 0 && validUserStatus(command.Status) &&
		command.Profile.UserID == command.UserID && command.Profile.Version == command.ExpectedProfileVersion+1 &&
		command.Profile.CreatedAt.IsZero() == false && command.Profile.UpdatedAt.Equal(command.Now) &&
		!command.Now.IsZero()
}

func validAdminPasswordResetCommand(command ports.IssueAdminPasswordResetCommand) bool {
	return strings.TrimSpace(command.UserID) != "" && command.ExpectedAuthorizationVersion > 0 &&
		!command.Now.IsZero() && command.Token.ID != "" && command.Token.UserID == command.UserID &&
		command.Token.Purpose == identitydomain.OneTimeTokenPurposePasswordReset && len(command.Token.TokenHash) > 0 &&
		command.Token.HashVersion > 0 && command.Token.HashKeyVersion > 0 &&
		command.Token.CreatedAt.Equal(command.Now) && command.Token.ExpiresAt.After(command.Token.CreatedAt) &&
		command.Delivery.TokenID == command.Token.ID && command.Delivery.KeyVersion > 0 &&
		len(command.Delivery.Nonce) == 12 && len(command.Delivery.Ciphertext) >= 17 &&
		command.Delivery.CreatedAt.Equal(command.Token.CreatedAt) &&
		command.Delivery.ExpiresAt.Equal(command.Token.ExpiresAt)
}

var _ ports.AdminUserLifecycleCommandRepository = (*AdminUserCommandRepository)(nil)
