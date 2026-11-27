package auth

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	platformmail "github.com/korwlik23/go-api-starter/internal/platform/mail"
)

var ErrInvalidPasswordResetFactory = errors.New("invalid password reset factory")

type PreparedPasswordReset struct {
	Token    identitydomain.OneTimeToken
	Delivery identitydomain.EncryptedTokenDelivery
	Message  platformmail.Message
}

type PasswordResetFactoryDependencies struct {
	Tokens   recoveryTokenGenerator
	Delivery recoveryDeliveryEncrypter
	NewID    func() (string, error)
	Now      func() time.Time
	TTL      time.Duration
}

type AdminPasswordResetFactory struct {
	dependencies PasswordResetFactoryDependencies
}

func NewAdminPasswordResetFactory(dependencies PasswordResetFactoryDependencies) (*AdminPasswordResetFactory, error) {
	if dependencies.Tokens == nil || dependencies.Delivery == nil || dependencies.NewID == nil ||
		dependencies.Now == nil || dependencies.TTL <= 0 {
		return nil, ErrInvalidPasswordResetFactory
	}
	return &AdminPasswordResetFactory{dependencies: dependencies}, nil
}

func (factory *AdminPasswordResetFactory) Prepare(userID, email, origin string) (PreparedPasswordReset, error) {
	if factory == nil || strings.TrimSpace(userID) == "" || strings.TrimSpace(email) == "" ||
		!validActivationOrigin(origin) {
		return PreparedPasswordReset{}, ErrInvalidPasswordResetFactory
	}
	tokenID, err := factory.dependencies.NewID()
	if err != nil || strings.TrimSpace(tokenID) == "" {
		return PreparedPasswordReset{}, ErrInvalidPasswordResetFactory
	}
	token, err := factory.dependencies.Tokens.Generate(
		string(identitydomain.OneTimeTokenPurposePasswordReset), tokenID, userID,
	)
	if err != nil || len(token.Raw) == 0 || token.HashVersion != platformcrypto.BoundTokenHashVersion || token.HashKeyVersion < 1 {
		return PreparedPasswordReset{}, ErrInvalidPasswordResetFactory
	}
	now := factory.dependencies.Now().UTC()
	if now.IsZero() {
		return PreparedPasswordReset{}, ErrInvalidPasswordResetFactory
	}
	expiresAt := now.Add(factory.dependencies.TTL)
	payload, err := json.Marshal(struct {
		Recipient string `json:"recipient"`
		Token     string `json:"token"`
	}{Recipient: email, Token: token.Raw})
	if err != nil {
		return PreparedPasswordReset{}, ErrInvalidPasswordResetFactory
	}
	envelope, err := factory.dependencies.Delivery.Encrypt(
		payload, recoveryDeliveryAssociatedData(tokenID, userID),
	)
	if err != nil {
		return PreparedPasswordReset{}, ErrInvalidPasswordResetFactory
	}
	prepared := PreparedPasswordReset{
		Token: identitydomain.OneTimeToken{
			ID: tokenID, UserID: userID, Purpose: identitydomain.OneTimeTokenPurposePasswordReset,
			TokenHash: identitydomain.TokenHash(token.Hash), HashVersion: token.HashVersion,
			HashKeyVersion: token.HashKeyVersion, CreatedAt: now, ExpiresAt: expiresAt,
		},
		Delivery: identitydomain.EncryptedTokenDelivery{
			TokenID: tokenID, KeyVersion: envelope.KeyVersion,
			Nonce: append([]byte(nil), envelope.Nonce...), Ciphertext: append([]byte(nil), envelope.Ciphertext...),
			CreatedAt: now, ExpiresAt: expiresAt,
		},
		Message: platformmail.Message{
			To: email, Subject: "Reset your password",
			Text: "Reset your password: " + strings.TrimRight(origin, "/") +
				"/identity/reset-password?token=" + url.QueryEscape(token.Raw),
		},
	}
	if prepared.Message.Validate() != nil || prepared.Delivery.KeyVersion < 1 ||
		len(prepared.Delivery.Nonce) != 12 || len(prepared.Delivery.Ciphertext) < 17 {
		return PreparedPasswordReset{}, ErrInvalidPasswordResetFactory
	}
	return prepared, nil
}

var _ interface {
	Prepare(string, string, string) (PreparedPasswordReset, error)
} = (*AdminPasswordResetFactory)(nil)
