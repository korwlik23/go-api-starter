package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"time"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	platformmail "github.com/korwlik23/go-api-starter/internal/platform/mail"
)

// recoveryMailTimeout bounds the background send so a stuck mail server
// cannot pile up goroutines.
const recoveryMailTimeout = 30 * time.Second

var ErrInvalidRecoveryRequest = errors.New("invalid recovery request dependencies")

type recoveryTokenGenerator interface {
	Generate(
		purpose string,
		tokenID string,
		userID string,
	) (platformcrypto.BoundToken, error)
}

type recoveryDeliveryEncrypter interface {
	Encrypt(
		plaintext []byte,
		associatedData []byte,
	) (platformcrypto.Envelope, error)
}

type RequestRecoveryDependencies struct {
	Users      ports.UserRepository
	Tokens     recoveryTokenGenerator
	Delivery   recoveryDeliveryEncrypter
	Repository ports.OneTimeTokenIssuer
	NewID      func() (string, error)
	Now        func() time.Time
	TTL        time.Duration
	Sender     platformmail.Sender
	// Origin is where the reset link points (the admin app that serves
	// /identity/reset-password).
	Origin string
	Logger *slog.Logger
	// Dispatch runs the email send. It defaults to a goroutine so the
	// response time does not reveal whether the address has an account.
	Dispatch func(func())
}

type RequestRecovery struct {
	dependencies RequestRecoveryDependencies
}

func NewRequestRecovery(
	dependencies RequestRecoveryDependencies,
) (*RequestRecovery, error) {
	if dependencies.Users == nil ||
		dependencies.Tokens == nil ||
		dependencies.Delivery == nil ||
		dependencies.Repository == nil ||
		dependencies.NewID == nil ||
		dependencies.Now == nil ||
		dependencies.TTL <= 0 ||
		dependencies.Sender == nil ||
		strings.TrimSpace(dependencies.Origin) == "" {
		return nil, ErrInvalidRecoveryRequest
	}
	if dependencies.Dispatch == nil {
		dependencies.Dispatch = func(send func()) { go send() }
	}
	return &RequestRecovery{dependencies: dependencies}, nil
}

func (useCase *RequestRecovery) Execute(ctx context.Context, email string) error {
	normalizedEmail := identitydomain.NormalizeEmail(email)
	user, err := useCase.dependencies.Users.FindByNormalizedEmail(ctx, normalizedEmail)
	if err != nil && !errors.Is(err, ports.ErrUserNotFound) {
		return err
	}
	eligible := err == nil && user.Status == identitydomain.UserStatusActive

	tokenID, err := useCase.dependencies.NewID()
	if err != nil {
		return err
	}
	tokenUserID := user.ID
	if tokenUserID == "" {
		tokenUserID = normalizedEmail
	}
	token, err := useCase.dependencies.Tokens.Generate(
		string(identitydomain.OneTimeTokenPurposePasswordReset),
		tokenID,
		tokenUserID,
	)
	if err != nil {
		return err
	}

	if !eligible {
		return nil
	}

	now := useCase.dependencies.Now()
	associatedData := recoveryDeliveryAssociatedData(tokenID, user.ID)
	payload, err := json.Marshal(struct {
		Recipient string `json:"recipient"`
		Token     string `json:"token"`
	}{
		Recipient: user.Email,
		Token:     token.Raw,
	})
	if err != nil {
		return err
	}
	envelope, err := useCase.dependencies.Delivery.Encrypt(
		payload,
		associatedData,
	)
	if err != nil {
		return err
	}

	record := identitydomain.OneTimeToken{
		ID:             tokenID,
		UserID:         user.ID,
		Purpose:        identitydomain.OneTimeTokenPurposePasswordReset,
		TokenHash:      identitydomain.TokenHash(token.Hash),
		HashVersion:    token.HashVersion,
		HashKeyVersion: token.HashKeyVersion,
		ExpiresAt:      now.Add(useCase.dependencies.TTL),
		CreatedAt:      now,
	}
	delivery := identitydomain.EncryptedTokenDelivery{
		TokenID:    tokenID,
		KeyVersion: envelope.KeyVersion,
		Nonce:      append([]byte(nil), envelope.Nonce...),
		Ciphertext: append([]byte(nil), envelope.Ciphertext...),
		ExpiresAt:  now.Add(useCase.dependencies.TTL),
		CreatedAt:  now,
	}
	if err := useCase.dependencies.Repository.Issue(ctx, record, delivery); err != nil {
		return err
	}
	useCase.send(ctx, platformmail.Message{
		To:      user.Email,
		Subject: "Reset your password",
		Text: "Reset your password: " + strings.TrimRight(useCase.dependencies.Origin, "/") +
			"/identity/reset-password?token=" + url.QueryEscape(token.Raw) +
			"\n\nIf you did not ask for this, ignore this email; your password stays the same.",
	})
	return nil
}

func (useCase *RequestRecovery) send(ctx context.Context, message platformmail.Message) {
	detached := context.WithoutCancel(ctx)
	useCase.dependencies.Dispatch(func() {
		sendCtx, cancel := context.WithTimeout(detached, recoveryMailTimeout)
		defer cancel()
		if err := useCase.dependencies.Sender.Send(sendCtx, message); err != nil && useCase.dependencies.Logger != nil {
			// The token is in the message; log only that the send failed.
			useCase.dependencies.Logger.Error("identity password recovery email delivery failed")
		}
	})
}

func recoveryDeliveryAssociatedData(tokenID, userID string) []byte {
	return []byte(strings.Join(
		[]string{"identity.password-recovery-delivery.v1", tokenID, userID},
		"\x00",
	))
}
