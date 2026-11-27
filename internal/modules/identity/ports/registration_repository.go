package ports

import (
	"context"
	"errors"
	"time"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
)

var (
	ErrActivationEmailConflict = errors.New("activation email conflict")
	ErrActivationUserNotFound  = errors.New("pending activation user not found")
	ErrActivationTokenNotFound = errors.New("activation token not found")
	ErrActivationTokenConflict = errors.New("activation token conflict")
)

type CreateUnverifiedUserCommand struct {
	User     identitydomain.User
	Profile  identitydomain.Profile
	Token    identitydomain.OneTimeToken
	Delivery identitydomain.EncryptedTokenDelivery
}

type ActivationTokenMetadata struct {
	ID             string
	UserID         string
	HashVersion    int16
	HashKeyVersion int64
	CreatedAt      time.Time
	ExpiresAt      time.Time
}

type CompleteActivationCommand struct {
	TokenID         string
	UserID          string
	CandidateHash   identitydomain.TokenHash
	HashVersion     int16
	NewPasswordHash string
	Now             time.Time
}

type RegistrationRepository interface {
	CreateUnverifiedUser(context.Context, CreateUnverifiedUserCommand) error
	FindPendingUserByEmail(context.Context, string) (identitydomain.User, error)
	IssueActivation(
		context.Context,
		string,
		identitydomain.OneTimeToken,
		identitydomain.EncryptedTokenDelivery,
	) error
	MarkActivationDelivered(context.Context, string, time.Time) error
	FindActivationToken(context.Context, string) (ActivationTokenMetadata, error)
	CompleteActivation(context.Context, CompleteActivationCommand) error
}
