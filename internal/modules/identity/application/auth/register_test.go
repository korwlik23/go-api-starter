package auth

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/mail"
	"github.com/stretchr/testify/require"
)

func TestRegistrationCreatesUnverifiedUserAndSendsActivation(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	repository := &registrationRepositoryStub{}
	sender := &activationSenderStub{}
	service, err := NewRegistration(RegistrationDependencies{
		Transactions: transactionStub{}, Repository: repository,
		Activations: activationPreparerStub{now: now}, Sender: sender,
		NewID: sequentialIDs("user-1"), Now: func() time.Time { return now },
		Origin: "https://public.example.test", Logger: slog.New(slog.NewTextHandler(ioDiscard{}, nil)),
	})
	require.NoError(t, err)

	err = service.Execute(context.Background(), RegisterCommand{
		Email: "  Person@Example.Test ", DisplayName: "  Example Person  ",
	})
	require.NoError(t, err)
	require.Equal(t, "person@example.test", repository.command.User.Email)
	require.Equal(t, identitydomain.UserStatusActive, repository.command.User.Status)
	require.Equal(t, "Example Person", repository.command.Profile.DisplayName)
	require.Equal(t, "UTC", repository.command.Profile.Timezone)
	require.Equal(t, identitydomain.OneTimeTokenPurposeUserActivation, repository.command.Token.Purpose)
	require.NotEqual(t, identitydomain.TokenHash{}, repository.command.Token.TokenHash)
	require.Equal(t, "person@example.test", sender.message.To)
	require.Contains(t, sender.message.Text, "https://public.example.test")
	require.Contains(t, sender.message.Text, "raw-activation-token")
}

func TestRegistrationDuplicateIsGenericAndDoesNotSendMail(t *testing.T) {
	repository := &registrationRepositoryStub{createErr: ports.ErrActivationEmailConflict}
	sender := &activationSenderStub{}
	service, err := NewRegistration(RegistrationDependencies{
		Transactions: transactionStub{}, Repository: repository,
		Activations: activationPreparerStub{now: time.Now()}, Sender: sender,
		NewID: sequentialIDs("user-1"), Now: time.Now, Origin: "https://public.example.test",
	})
	require.NoError(t, err)
	require.NoError(t, service.Execute(context.Background(), RegisterCommand{Email: "person@example.test"}))
	require.Empty(t, sender.message.To)
}

func TestRegistrationDeliveryFailureIsGenericAndDoesNotLogMessage(t *testing.T) {
	repository := &registrationRepositoryStub{}
	sender := &activationSenderStub{err: errors.New("smtp failure with raw-activation-token")}
	logOutput := &strings.Builder{}
	service, err := NewRegistration(RegistrationDependencies{
		Transactions: transactionStub{}, Repository: repository,
		Activations: activationPreparerStub{now: time.Now()}, Sender: sender,
		NewID: sequentialIDs("user-1"), Now: time.Now, Origin: "https://public.example.test",
		Logger: slog.New(slog.NewTextHandler(logOutput, nil)),
	})
	require.NoError(t, err)
	require.NoError(t, service.Execute(context.Background(), RegisterCommand{Email: "person@example.test"}))
	require.NotContains(t, logOutput.String(), "raw-activation-token")
	require.NotContains(t, logOutput.String(), "person@example.test")
}

func TestResendVerificationIsGenericForUnknownOrVerifiedEmails(t *testing.T) {
	for _, repositoryError := range []error{ports.ErrActivationUserNotFound, nil} {
		repository := &registrationRepositoryStub{pendingUserErr: repositoryError}
		sender := &activationSenderStub{}
		service, err := NewResendVerification(ResendVerificationDependencies{
			Transactions: transactionStub{}, Repository: repository,
			Activations: activationPreparerStub{now: time.Now()}, Sender: sender,
			Now: time.Now, Origin: "https://public.example.test",
		})
		require.NoError(t, err)
		if repositoryError == nil {
			repository.pendingUser = identitydomain.User{
				ID: "user-1", Email: "person@example.test", Status: identitydomain.UserStatusActive,
			}
		}
		require.NoError(t, service.Execute(context.Background(), "person@example.test"))
		if repositoryError != nil {
			require.Empty(t, sender.message.To)
		} else {
			require.Equal(t, "person@example.test", sender.message.To)
		}
	}
}

var _ database.Transactor = transactionStub{}
var _ mail.Sender = (*activationSenderStub)(nil)

type registrationRepositoryStub struct {
	command        ports.CreateUnverifiedUserCommand
	createErr      error
	pendingUser    identitydomain.User
	pendingUserErr error
	issueErr       error
	markDelivered  bool
}

func (stub *registrationRepositoryStub) CreateUnverifiedUser(
	_ context.Context,
	command ports.CreateUnverifiedUserCommand,
) error {
	stub.command = command
	return stub.createErr
}

func (stub *registrationRepositoryStub) FindPendingUserByEmail(context.Context, string) (identitydomain.User, error) {
	return stub.pendingUser, stub.pendingUserErr
}

func (stub *registrationRepositoryStub) IssueActivation(context.Context, string, identitydomain.OneTimeToken, identitydomain.EncryptedTokenDelivery) error {
	return stub.issueErr
}

func (stub *registrationRepositoryStub) MarkActivationDelivered(context.Context, string, time.Time) error {
	stub.markDelivered = true
	return nil
}

func (stub *registrationRepositoryStub) FindActivationToken(context.Context, string) (ports.ActivationTokenMetadata, error) {
	return ports.ActivationTokenMetadata{}, ports.ErrActivationTokenNotFound
}

func (stub *registrationRepositoryStub) CompleteActivation(context.Context, ports.CompleteActivationCommand) error {
	return nil
}

type activationPreparerStub struct{ now time.Time }

func (stub activationPreparerStub) Prepare(userID, email, origin string) (PreparedActivation, error) {
	now := stub.now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return PreparedActivation{
		Token: identitydomain.OneTimeToken{
			ID: "activation-1", UserID: userID, Purpose: identitydomain.OneTimeTokenPurposeUserActivation,
			TokenHash: identitydomain.TokenHash{1}, HashVersion: platformcrypto.BoundTokenHashVersion,
			HashKeyVersion: 1, CreatedAt: now, ExpiresAt: now.Add(time.Hour),
		},
		Delivery: identitydomain.EncryptedTokenDelivery{
			TokenID: "activation-1", KeyVersion: 1, Nonce: make([]byte, 12),
			Ciphertext: make([]byte, 32), CreatedAt: now, ExpiresAt: now.Add(time.Hour),
		},
		Message: mail.Message{
			To: email, Subject: "Set your password",
			Text: origin + "/identity/activate?token=raw-activation-token",
		},
	}, nil
}

type activationSenderStub struct {
	message mail.Message
	err     error
}

func (stub *activationSenderStub) Send(_ context.Context, message mail.Message) error {
	stub.message = message
	return stub.err
}

type transactionStub struct{}

func (transactionStub) WithinTransaction(ctx context.Context, operation func(context.Context) error) error {
	return operation(ctx)
}

func sequentialIDs(values ...string) func() (string, error) {
	index := 0
	return func() (string, error) {
		if index >= len(values) {
			return "", errors.New("no more IDs")
		}
		value := values[index]
		index++
		return value, nil
	}
}

type ioDiscard struct{}

func (ioDiscard) Write(buffer []byte) (int, error) { return len(buffer), nil }
