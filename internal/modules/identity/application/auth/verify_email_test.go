package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/stretchr/testify/require"
)

func TestEmailActivationSetsPasswordAndConsumesToken(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	repository := &activationRepositoryStub{
		metadata: ports.ActivationTokenMetadata{
			ID: "activation-1", UserID: "user-1", HashVersion: 1, HashKeyVersion: 2,
			CreatedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Minute),
		},
	}
	service, err := NewEmailActivation(EmailActivationDependencies{
		Repository: repository, Tokens: activationTokenCodecStub{}, Passwords: passwordHasherStub{},
		Now: func() time.Time { return now },
	})
	require.NoError(t, err)
	require.NoError(t, service.Execute(context.Background(), ActivateEmailCommand{
		RawToken: "raw-activation-token", NewPassword: "correct horse battery staple",
	}))
	require.Equal(t, "activation-1", repository.command.TokenID)
	require.Equal(t, "user-1", repository.command.UserID)
	require.Equal(t, "argon2-hash", repository.command.NewPasswordHash)
	require.NotEqual(t, identitydomain.TokenHash{}, repository.command.CandidateHash)
	require.Equal(t, now, repository.command.Now)
}

func TestEmailActivationRejectsExpiredAndReusedTokens(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	for _, testCase := range []struct {
		name     string
		metadata ports.ActivationTokenMetadata
		complete error
	}{
		{
			name: "expired",
			metadata: ports.ActivationTokenMetadata{
				ID: "activation-1", UserID: "user-1", HashVersion: 1, HashKeyVersion: 2,
				CreatedAt: now.Add(-time.Hour), ExpiresAt: now,
			},
		},
		{
			name: "reused",
			metadata: ports.ActivationTokenMetadata{
				ID: "activation-1", UserID: "user-1", HashVersion: 1, HashKeyVersion: 2,
				CreatedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Minute),
			},
			complete: ports.ErrActivationTokenConflict,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			repository := &activationRepositoryStub{metadata: testCase.metadata, completeErr: testCase.complete}
			service, err := NewEmailActivation(EmailActivationDependencies{
				Repository: repository, Tokens: activationTokenCodecStub{}, Passwords: passwordHasherStub{},
				Now: func() time.Time { return now },
			})
			require.NoError(t, err)
			err = service.Execute(context.Background(), ActivateEmailCommand{
				RawToken: "raw-activation-token", NewPassword: "correct horse battery staple",
			})
			require.ErrorIs(t, err, ErrActivationInvalid)
			if testCase.name == "expired" {
				require.Zero(t, repository.completeCalls)
			}
		})
	}
}

func TestEmailActivationDoesNotMaskRepositoryFailureAsInvalidToken(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	storageFailure := errors.New("database unavailable")
	repository := &activationRepositoryStub{metadataErr: storageFailure}
	service, err := NewEmailActivation(EmailActivationDependencies{
		Repository: repository, Tokens: activationTokenCodecStub{}, Passwords: passwordHasherStub{},
		Now: func() time.Time { return now },
	})
	require.NoError(t, err)
	err = service.Execute(context.Background(), ActivateEmailCommand{
		RawToken: "raw-activation-token", NewPassword: "correct horse battery staple",
	})
	require.ErrorIs(t, err, storageFailure)
}

func TestEmailActivationRequiresAnonymousSessionSafePasswordShape(t *testing.T) {
	repository := &activationRepositoryStub{}
	service, err := NewEmailActivation(EmailActivationDependencies{
		Repository: repository, Tokens: activationTokenCodecStub{}, Passwords: passwordHasherStub{}, Now: time.Now,
	})
	require.NoError(t, err)
	for _, password := range []string{"short", string(make([]byte, 129))} {
		err := service.Execute(context.Background(), ActivateEmailCommand{
			RawToken: "raw-activation-token", NewPassword: password,
		})
		require.ErrorIs(t, err, ErrInvalidActivationCommand)
	}
	require.Zero(t, repository.completeCalls)
}

type activationRepositoryStub struct {
	metadata      ports.ActivationTokenMetadata
	metadataErr   error
	command       ports.CompleteActivationCommand
	completeErr   error
	completeCalls int
}

func (stub *activationRepositoryStub) CreateUnverifiedUser(context.Context, ports.CreateUnverifiedUserCommand) error {
	return nil
}

func (stub *activationRepositoryStub) FindPendingUserByEmail(context.Context, string) (identitydomain.User, error) {
	return identitydomain.User{}, ports.ErrActivationUserNotFound
}

func (stub *activationRepositoryStub) IssueActivation(context.Context, string, identitydomain.OneTimeToken, identitydomain.EncryptedTokenDelivery) error {
	return nil
}

func (stub *activationRepositoryStub) MarkActivationDelivered(context.Context, string, time.Time) error {
	return nil
}

func (stub *activationRepositoryStub) FindActivationToken(context.Context, string) (ports.ActivationTokenMetadata, error) {
	return stub.metadata, stub.metadataErr
}

func (stub *activationRepositoryStub) CompleteActivation(_ context.Context, command ports.CompleteActivationCommand) error {
	stub.completeCalls++
	stub.command = command
	return stub.completeErr
}

type activationTokenCodecStub struct{}

func (activationTokenCodecStub) Parse(raw string) (string, bool) {
	return "activation-1", raw == "raw-activation-token"
}

func (activationTokenCodecStub) Hash(_, _, _, _ string, _ int64) [32]byte {
	var hash [32]byte
	hash[0] = 1
	return hash
}

type passwordHasherStub struct{}

func (passwordHasherStub) Hash(string) (string, error) { return "argon2-hash", nil }
