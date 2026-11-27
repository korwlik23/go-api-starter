package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	platformmail "github.com/korwlik23/go-api-starter/internal/platform/mail"
)

var (
	ErrInvalidRegistrationDependencies = errors.New("invalid registration dependencies")
	ErrInvalidRegistrationCommand      = errors.New("invalid registration command")
)

type PreparedActivation struct {
	Token    identitydomain.OneTimeToken
	Delivery identitydomain.EncryptedTokenDelivery
	Message  platformmail.Message
}

type activationPreparer interface {
	Prepare(userID, email, origin string) (PreparedActivation, error)
}

type RegistrationDependencies struct {
	Transactions database.Transactor
	Repository   ports.RegistrationRepository
	Activations  activationPreparer
	Sender       platformmail.Sender
	NewID        func() (string, error)
	Now          func() time.Time
	Origin       string
	Logger       *slog.Logger
}

type RegisterCommand struct {
	Email       string
	DisplayName string
}

type Registration struct{ dependencies RegistrationDependencies }

func NewRegistration(dependencies RegistrationDependencies) (*Registration, error) {
	if dependencies.Transactions == nil || dependencies.Repository == nil ||
		dependencies.Activations == nil || dependencies.Sender == nil ||
		dependencies.NewID == nil || dependencies.Now == nil || strings.TrimSpace(dependencies.Origin) == "" {
		return nil, ErrInvalidRegistrationDependencies
	}
	return &Registration{dependencies: dependencies}, nil
}

func (service *Registration) Execute(ctx context.Context, command RegisterCommand) error {
	if service == nil || ctx == nil {
		return ErrInvalidRegistrationCommand
	}
	email, valid := normalizedRegistrationEmail(command.Email)
	displayName := strings.TrimSpace(command.DisplayName)
	if !valid || utf8.RuneCountInString(displayName) > 128 {
		return ErrInvalidRegistrationCommand
	}
	userID, err := service.dependencies.NewID()
	if err != nil || strings.TrimSpace(userID) == "" {
		return ErrInvalidRegistrationCommand
	}
	now := service.dependencies.Now().UTC()
	if now.IsZero() {
		return ErrInvalidRegistrationCommand
	}
	user := identitydomain.User{
		ID: userID, Email: email, Status: identitydomain.UserStatusActive,
		AuthorizationVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	activation, err := service.dependencies.Activations.Prepare(userID, email, service.dependencies.Origin)
	if err != nil {
		return err
	}
	if err := validatePreparedActivation(user, activation); err != nil {
		return err
	}
	profile := identitydomain.Profile{
		UserID: userID, DisplayName: displayName, Timezone: "UTC",
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	err = service.dependencies.Transactions.WithinTransaction(ctx, func(transactionContext context.Context) error {
		return service.dependencies.Repository.CreateUnverifiedUser(transactionContext, ports.CreateUnverifiedUserCommand{
			User: user, Profile: profile, Token: activation.Token, Delivery: activation.Delivery,
		})
	})
	if errors.Is(err, ports.ErrActivationEmailConflict) {
		return nil
	}
	if err != nil {
		return err
	}
	service.deliver(ctx, activation)
	return nil
}

type ResendVerificationDependencies struct {
	Transactions database.Transactor
	Repository   ports.RegistrationRepository
	Activations  activationPreparer
	Sender       platformmail.Sender
	Now          func() time.Time
	Origin       string
	Logger       *slog.Logger
}

type ResendVerification struct {
	dependencies ResendVerificationDependencies
}

func NewResendVerification(dependencies ResendVerificationDependencies) (*ResendVerification, error) {
	if dependencies.Transactions == nil || dependencies.Repository == nil ||
		dependencies.Activations == nil || dependencies.Sender == nil ||
		dependencies.Now == nil || strings.TrimSpace(dependencies.Origin) == "" {
		return nil, ErrInvalidRegistrationDependencies
	}
	return &ResendVerification{dependencies: dependencies}, nil
}

func (service *ResendVerification) Execute(ctx context.Context, rawEmail string) error {
	if service == nil || ctx == nil {
		return ErrInvalidRegistrationCommand
	}
	email, valid := normalizedRegistrationEmail(rawEmail)
	if !valid {
		return ErrInvalidRegistrationCommand
	}
	user, err := service.dependencies.Repository.FindPendingUserByEmail(ctx, email)
	if errors.Is(err, ports.ErrActivationUserNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	activation, err := service.dependencies.Activations.Prepare(user.ID, user.Email, service.dependencies.Origin)
	if err != nil {
		return err
	}
	if err := validatePreparedActivation(user, activation); err != nil {
		return err
	}
	createdAt := service.dependencies.Now().UTC()
	err = service.dependencies.Transactions.WithinTransaction(ctx, func(transactionContext context.Context) error {
		return service.dependencies.Repository.IssueActivation(
			transactionContext, user.ID, activation.Token, activation.Delivery,
		)
	})
	if errors.Is(err, ports.ErrActivationUserNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	service.deliver(ctx, activation, createdAt)
	return nil
}

func (service *Registration) deliver(ctx context.Context, activation PreparedActivation) {
	deliverActivation(ctx, service.dependencies.Sender, service.dependencies.Repository,
		service.dependencies.Logger, service.dependencies.Now, activation)
}

func (service *ResendVerification) deliver(
	ctx context.Context,
	activation PreparedActivation,
	createdAt time.Time,
) {
	deliverActivation(ctx, service.dependencies.Sender, service.dependencies.Repository,
		service.dependencies.Logger, func() time.Time { return createdAt }, activation)
}

func deliverActivation(
	ctx context.Context,
	sender platformmail.Sender,
	repository ports.RegistrationRepository,
	logger *slog.Logger,
	now func() time.Time,
	activation PreparedActivation,
) {
	if err := sender.Send(ctx, activation.Message); err != nil {
		if logger != nil {
			logger.Error("identity activation email delivery failed")
		}
		return
	}
	if err := repository.MarkActivationDelivered(ctx, activation.Token.ID, now().UTC()); err != nil && logger != nil {
		logger.Error("identity activation delivery status could not be recorded")
	}
}

func validatePreparedActivation(user identitydomain.User, activation PreparedActivation) error {
	if activation.Token.ID == "" || activation.Token.UserID != user.ID ||
		activation.Token.Purpose != identitydomain.OneTimeTokenPurposeUserActivation ||
		activation.Token.HashVersion < 1 || activation.Token.HashKeyVersion < 1 ||
		!activation.Token.ExpiresAt.After(activation.Token.CreatedAt) ||
		activation.Delivery.TokenID != activation.Token.ID || activation.Delivery.KeyVersion < 1 ||
		len(activation.Delivery.Nonce) != 12 || len(activation.Delivery.Ciphertext) < 17 ||
		!activation.Delivery.ExpiresAt.After(activation.Delivery.CreatedAt) ||
		activation.Message.To != user.Email || activation.Message.Validate() != nil {
		return ErrInvalidRegistrationDependencies
	}
	return nil
}

func normalizedRegistrationEmail(raw string) (string, bool) {
	email := identitydomain.NormalizeEmail(raw)
	if email == "" || len(email) > 320 {
		return "", false
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return "", false
	}
	return email, true
}
