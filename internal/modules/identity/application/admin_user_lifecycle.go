package application

import (
	"context"
	"errors"
	"log/slog"
	netmail "net/mail"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	authdomain "github.com/korwlik23/go-api-starter/internal/modules/authorization/domain"
	identitymodule "github.com/korwlik23/go-api-starter/internal/modules/identity"
	authapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/auth"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	platformmail "github.com/korwlik23/go-api-starter/internal/platform/mail"
)

var (
	ErrInvalidAdminUserLifecycleService = errors.New("invalid admin user lifecycle service")
	ErrAdminUserLifecycleDenied         = errors.New("admin user lifecycle permission denied")
	ErrInvalidAdminUserLifecycleCommand = errors.New("invalid admin user lifecycle command")
	ErrAdminUserEmailConflict           = errors.New("admin user email already exists")
	ErrAdminUserPasswordResetConflict   = errors.New("admin user password reset is not allowed")
)

type AdminUserLifecycleAuditor interface {
	RecordAdminUserLifecycle(context.Context, AdminUserLifecycleAuditEvent) error
}

type AdminUserLifecycleAuditEvent struct {
	ActorUserID    string
	RequestID      string
	UserID         string
	Action         string
	Status         identitydomain.UserStatus
	ProfileVersion int64
}

type adminActivationPreparer interface {
	Prepare(userID, email, origin string) (authapp.PreparedActivation, error)
}

type adminPasswordResetPreparer interface {
	Prepare(userID, email, origin string) (authapp.PreparedPasswordReset, error)
}

type AdminUserLifecycleDependencies struct {
	Transactions   database.Transactor
	Authorizer     AdminUserPermissionAuthorizer
	Query          ports.AdminUserQueryRepository
	Registration   ports.RegistrationRepository
	Commands       ports.AdminUserLifecycleCommandRepository
	Auditor        AdminUserLifecycleAuditor
	Activations    adminActivationPreparer
	PasswordResets adminPasswordResetPreparer
	Sender         platformmail.Sender
	NewID          func() (string, error)
	Now            func() time.Time
	Origin         string
	Logger         *slog.Logger
}

type CreateAdminUserCommand struct {
	ActorUserID     string
	RequestID       string
	Email           string
	DisplayName     string
	Timezone        string
	PreferredLocale string
}

type UpdateAdminUserCommand struct {
	ActorUserID            string
	RequestID              string
	UserID                 string
	ExpectedVersion        int64
	ExpectedProfileVersion int64
	Status                 identitydomain.UserStatus
	DisplayName            string
	Timezone               string
	PreferredLocale        string
}

type RequestAdminUserPasswordResetCommand struct {
	ActorUserID string
	RequestID   string
	UserID      string
}

type AdminUserLifecycleService struct {
	dependencies AdminUserLifecycleDependencies
}

func NewAdminUserLifecycleService(dependencies AdminUserLifecycleDependencies) (*AdminUserLifecycleService, error) {
	if dependencies.Transactions == nil || dependencies.Authorizer == nil || dependencies.Query == nil ||
		dependencies.Registration == nil || dependencies.Commands == nil || dependencies.Auditor == nil ||
		dependencies.Activations == nil || dependencies.PasswordResets == nil || dependencies.Sender == nil ||
		dependencies.NewID == nil || dependencies.Now == nil || strings.TrimSpace(dependencies.Origin) == "" {
		return nil, ErrInvalidAdminUserLifecycleService
	}
	if !validAdminLifecycleOrigin(dependencies.Origin) {
		return nil, ErrInvalidAdminUserLifecycleService
	}
	return &AdminUserLifecycleService{dependencies: dependencies}, nil
}

func (service *AdminUserLifecycleService) Create(
	ctx context.Context,
	command CreateAdminUserCommand,
) (ports.AdminUserDetail, error) {
	if service == nil || ctx == nil || strings.TrimSpace(command.ActorUserID) == "" {
		return ports.AdminUserDetail{}, ErrInvalidAdminUserLifecycleCommand
	}
	if err := service.authorize(ctx, command.ActorUserID, identitymodule.PermissionUsersCreateSystem); err != nil {
		return ports.AdminUserDetail{}, err
	}
	email, ok := normalizedAdminUserEmail(command.Email)
	displayName := strings.TrimSpace(command.DisplayName)
	timezone := strings.TrimSpace(command.Timezone)
	preferredLocale := strings.TrimSpace(command.PreferredLocale)
	if !ok || utf8.RuneCountInString(displayName) > 128 || utf8.RuneCountInString(timezone) > 64 ||
		utf8.RuneCountInString(preferredLocale) > 32 || !validAdminUserTimezone(timezone) {
		return ports.AdminUserDetail{}, ErrInvalidAdminUserLifecycleCommand
	}
	userID, err := service.dependencies.NewID()
	if err != nil || strings.TrimSpace(userID) == "" {
		return ports.AdminUserDetail{}, ErrInvalidAdminUserLifecycleCommand
	}
	now := service.dependencies.Now().UTC()
	if now.IsZero() {
		return ports.AdminUserDetail{}, ErrInvalidAdminUserLifecycleCommand
	}
	user := identitydomain.User{
		ID: userID, Email: email, Status: identitydomain.UserStatusActive,
		AuthorizationVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	profile := identitydomain.Profile{
		UserID: userID, DisplayName: displayName, Timezone: defaultAdminUserTimezone(timezone),
		PreferredLocale: preferredLocale, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	activation, err := service.dependencies.Activations.Prepare(userID, email, service.dependencies.Origin)
	if err != nil || !validPreparedAdminActivation(user, activation) {
		return ports.AdminUserDetail{}, ErrInvalidAdminUserLifecycleCommand
	}
	create := ports.CreateUnverifiedUserCommand{
		User: user, Profile: profile, Token: activation.Token, Delivery: activation.Delivery,
	}
	err = service.dependencies.Transactions.WithinTransaction(ctx, func(tx context.Context) error {
		if createErr := service.dependencies.Registration.CreateUnverifiedUser(tx, create); createErr != nil {
			return createErr
		}
		return service.dependencies.Auditor.RecordAdminUserLifecycle(tx, AdminUserLifecycleAuditEvent{
			ActorUserID: command.ActorUserID, RequestID: command.RequestID,
			UserID: userID, Action: "identity.user.created", Status: user.Status,
			ProfileVersion: profile.Version,
		})
	})
	if errors.Is(err, ports.ErrActivationEmailConflict) {
		return ports.AdminUserDetail{}, ErrAdminUserEmailConflict
	}
	if err != nil {
		return ports.AdminUserDetail{}, err
	}
	service.deliver(ctx, activation.Message, "identity admin invitation delivery failed")
	return ports.AdminUserDetail{User: user, Profile: profile, EmailVerified: false, Memberships: []ports.AdminUserMembership{}}, nil
}

func (service *AdminUserLifecycleService) Update(
	ctx context.Context,
	command UpdateAdminUserCommand,
) (ports.AdminUserDetail, error) {
	if service == nil || ctx == nil || strings.TrimSpace(command.ActorUserID) == "" ||
		strings.TrimSpace(command.UserID) == "" || command.ExpectedVersion < 1 ||
		command.ExpectedProfileVersion < 1 || !validAdminUserStatus(command.Status) {
		return ports.AdminUserDetail{}, ErrInvalidAdminUserLifecycleCommand
	}
	if err := service.authorize(ctx, command.ActorUserID, identitymodule.PermissionUsersUpdateSystem); err != nil {
		return ports.AdminUserDetail{}, err
	}
	current, err := service.dependencies.Query.FindAdminUser(ctx, command.UserID)
	if err != nil {
		return ports.AdminUserDetail{}, err
	}
	now := service.dependencies.Now().UTC()
	if now.IsZero() {
		return ports.AdminUserDetail{}, ErrInvalidAdminUserLifecycleCommand
	}
	profile, err := current.Profile.Update(command.DisplayName, command.Timezone,
		command.PreferredLocale, command.ExpectedProfileVersion, now)
	if err != nil {
		return ports.AdminUserDetail{}, ErrInvalidAdminUserLifecycleCommand
	}
	var updated identitydomain.User
	err = service.dependencies.Transactions.WithinTransaction(ctx, func(tx context.Context) error {
		var updateErr error
		updated, profile, updateErr = service.dependencies.Commands.UpdateAdminUser(tx, ports.UpdateAdminUserCommand{
			UserID: command.UserID, ExpectedAuthorizationVersion: command.ExpectedVersion,
			ExpectedProfileVersion: command.ExpectedProfileVersion, Status: command.Status,
			Profile: profile, Now: now,
		})
		if updateErr != nil {
			return updateErr
		}
		return service.dependencies.Auditor.RecordAdminUserLifecycle(tx, AdminUserLifecycleAuditEvent{
			ActorUserID: command.ActorUserID, RequestID: command.RequestID,
			UserID: updated.ID, Action: "identity.user.updated", Status: updated.Status,
			ProfileVersion: profile.Version,
		})
	})
	if err != nil {
		return ports.AdminUserDetail{}, err
	}
	current.User = updated
	current.Profile = profile
	return current, nil
}

func (service *AdminUserLifecycleService) RequestPasswordReset(
	ctx context.Context,
	command RequestAdminUserPasswordResetCommand,
) error {
	if service == nil || ctx == nil || strings.TrimSpace(command.ActorUserID) == "" || strings.TrimSpace(command.UserID) == "" {
		return ErrInvalidAdminUserLifecycleCommand
	}
	if err := service.authorize(ctx, command.ActorUserID, identitymodule.PermissionUsersPasswordResetSystem); err != nil {
		return err
	}
	detail, err := service.dependencies.Query.FindAdminUser(ctx, command.UserID)
	if err != nil {
		return err
	}
	if detail.User.Status != identitydomain.UserStatusActive || !detail.EmailVerified {
		return ErrAdminUserPasswordResetConflict
	}
	prepared, err := service.dependencies.PasswordResets.Prepare(
		detail.User.ID, detail.User.Email, service.dependencies.Origin,
	)
	if err != nil || !validPreparedAdminPasswordReset(detail.User, prepared) {
		return ErrInvalidAdminUserLifecycleCommand
	}
	now := service.dependencies.Now().UTC()
	if now.IsZero() {
		return ErrInvalidAdminUserLifecycleCommand
	}
	err = service.dependencies.Transactions.WithinTransaction(ctx, func(tx context.Context) error {
		if resetErr := service.dependencies.Commands.IssueAdminPasswordReset(tx, ports.IssueAdminPasswordResetCommand{
			UserID: detail.User.ID, ExpectedAuthorizationVersion: detail.User.AuthorizationVersion,
			Token: prepared.Token, Delivery: prepared.Delivery, Now: now,
		}); resetErr != nil {
			return resetErr
		}
		return service.dependencies.Auditor.RecordAdminUserLifecycle(tx, AdminUserLifecycleAuditEvent{
			ActorUserID: command.ActorUserID, RequestID: command.RequestID,
			UserID: detail.User.ID, Action: "identity.user.password_reset.requested",
			Status: detail.User.Status,
		})
	})
	if err != nil {
		return err
	}
	service.deliver(ctx, prepared.Message, "identity admin password reset delivery failed")
	return nil
}

func (service *AdminUserLifecycleService) authorize(ctx context.Context, actor, rawPermission string) error {
	permission, err := authdomain.ParsePermissionKey(rawPermission)
	if err != nil {
		return ErrAdminUserLifecycleDenied
	}
	allowed, err := service.dependencies.Authorizer.Allowed(ctx, actor, permission)
	if err != nil || !allowed {
		return ErrAdminUserLifecycleDenied
	}
	return nil
}

func (service *AdminUserLifecycleService) deliver(ctx context.Context, message platformmail.Message, failure string) {
	if err := service.dependencies.Sender.Send(ctx, message); err != nil && service.dependencies.Logger != nil {
		service.dependencies.Logger.Error(failure)
	}
}

func normalizedAdminUserEmail(raw string) (string, bool) {
	email := identitydomain.NormalizeEmail(raw)
	if email == "" || len(email) > 320 {
		return "", false
	}
	address, err := netmail.ParseAddress(email)
	return email, err == nil && address.Address == email
}

func validAdminUserTimezone(timezone string) bool {
	if timezone == "" {
		return true
	}
	_, err := time.LoadLocation(timezone)
	return err == nil
}

func defaultAdminUserTimezone(timezone string) string {
	if timezone == "" {
		return "UTC"
	}
	return timezone
}

func validAdminLifecycleOrigin(origin string) bool {
	parsed, err := url.Parse(strings.TrimSpace(origin))
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") &&
		parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" &&
		!parsed.ForceQuery && parsed.Fragment == ""
}

func validPreparedAdminActivation(user identitydomain.User, prepared authapp.PreparedActivation) bool {
	return prepared.Token.ID != "" && prepared.Token.UserID == user.ID &&
		prepared.Token.Purpose == identitydomain.OneTimeTokenPurposeUserActivation &&
		prepared.Token.HashVersion == platformcrypto.BoundTokenHashVersion && prepared.Token.HashKeyVersion > 0 &&
		prepared.Token.ExpiresAt.After(prepared.Token.CreatedAt) &&
		prepared.Delivery.TokenID == prepared.Token.ID && prepared.Delivery.KeyVersion > 0 &&
		len(prepared.Delivery.Nonce) == 12 && len(prepared.Delivery.Ciphertext) >= 17 &&
		prepared.Delivery.CreatedAt.Equal(prepared.Token.CreatedAt) &&
		prepared.Delivery.ExpiresAt.Equal(prepared.Token.ExpiresAt) &&
		prepared.Message.To == user.Email && prepared.Message.Validate() == nil
}

func validPreparedAdminPasswordReset(user identitydomain.User, prepared authapp.PreparedPasswordReset) bool {
	return prepared.Token.ID != "" && prepared.Token.UserID == user.ID &&
		prepared.Token.Purpose == identitydomain.OneTimeTokenPurposePasswordReset &&
		prepared.Token.HashVersion == platformcrypto.BoundTokenHashVersion && prepared.Token.HashKeyVersion > 0 &&
		prepared.Token.ExpiresAt.After(prepared.Token.CreatedAt) &&
		prepared.Delivery.TokenID == prepared.Token.ID && prepared.Delivery.KeyVersion > 0 &&
		len(prepared.Delivery.Nonce) == 12 && len(prepared.Delivery.Ciphertext) >= 17 &&
		prepared.Delivery.CreatedAt.Equal(prepared.Token.CreatedAt) &&
		prepared.Delivery.ExpiresAt.Equal(prepared.Token.ExpiresAt) &&
		prepared.Message.To == user.Email && prepared.Message.Validate() == nil
}

var _ AdminUserPermissionAuthorizer = (interface {
	Allowed(context.Context, string, authdomain.PermissionKey) (bool, error)
})(nil)
