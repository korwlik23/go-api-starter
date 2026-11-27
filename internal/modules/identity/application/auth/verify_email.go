package auth

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
)

var (
	ErrInvalidEmailActivationDependencies = errors.New("invalid email activation dependencies")
	ErrInvalidActivationCommand           = errors.New("invalid email activation command")
	ErrActivationInvalid                  = errors.New("activation token is invalid or expired")
)

type activationTokenCodec interface {
	Parse(raw string) (tokenID string, ok bool)
	Hash(purpose, tokenID, userID, raw string, keyVersion int64) [32]byte
}

type activationPasswordHasher interface {
	Hash(password string) (string, error)
}

type EmailActivationDependencies struct {
	Repository ports.RegistrationRepository
	Tokens     activationTokenCodec
	Passwords  activationPasswordHasher
	Now        func() time.Time
}

type ActivateEmailCommand struct {
	RawToken    string
	NewPassword string
}

type EmailActivation struct{ dependencies EmailActivationDependencies }

func NewEmailActivation(dependencies EmailActivationDependencies) (*EmailActivation, error) {
	if dependencies.Repository == nil || dependencies.Tokens == nil ||
		dependencies.Passwords == nil || dependencies.Now == nil {
		return nil, ErrInvalidEmailActivationDependencies
	}
	return &EmailActivation{dependencies: dependencies}, nil
}

func (service *EmailActivation) Execute(ctx context.Context, command ActivateEmailCommand) error {
	if service == nil || ctx == nil || len(command.RawToken) == 0 ||
		utf8.RuneCountInString(command.NewPassword) < 12 ||
		utf8.RuneCountInString(command.NewPassword) > 128 {
		return ErrInvalidActivationCommand
	}
	tokenID, valid := service.dependencies.Tokens.Parse(command.RawToken)
	if !valid || strings.TrimSpace(tokenID) == "" {
		return ErrActivationInvalid
	}
	metadata, err := service.dependencies.Repository.FindActivationToken(ctx, tokenID)
	if errors.Is(err, ports.ErrActivationTokenNotFound) {
		return ErrActivationInvalid
	}
	if err != nil {
		return err
	}
	if metadata.ID != tokenID || metadata.UserID == "" ||
		metadata.HashVersion != platformcrypto.BoundTokenHashVersion || metadata.HashKeyVersion < 1 {
		return ErrActivationInvalid
	}
	now := service.dependencies.Now().UTC()
	if now.IsZero() || metadata.CreatedAt.IsZero() || !metadata.ExpiresAt.After(now) ||
		metadata.CreatedAt.After(now) || !metadata.ExpiresAt.After(metadata.CreatedAt) {
		return ErrActivationInvalid
	}
	candidateHash := service.dependencies.Tokens.Hash(
		string(identitydomain.OneTimeTokenPurposeUserActivation), tokenID,
		metadata.UserID, command.RawToken, metadata.HashKeyVersion,
	)
	passwordHash, err := service.dependencies.Passwords.Hash(command.NewPassword)
	if err != nil || strings.TrimSpace(passwordHash) == "" {
		return ErrInvalidActivationCommand
	}
	err = service.dependencies.Repository.CompleteActivation(ctx, ports.CompleteActivationCommand{
		TokenID: tokenID, UserID: metadata.UserID,
		CandidateHash: identitydomain.TokenHash(candidateHash),
		HashVersion:   metadata.HashVersion, NewPasswordHash: passwordHash, Now: now,
	})
	if errors.Is(err, ports.ErrActivationTokenNotFound) || errors.Is(err, ports.ErrActivationTokenConflict) {
		return ErrActivationInvalid
	}
	return err
}
