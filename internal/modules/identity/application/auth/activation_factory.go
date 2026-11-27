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

var ErrInvalidActivationFactory = errors.New("invalid activation factory")

type ActivationFactoryDependencies struct {
	Tokens   recoveryTokenGenerator
	Delivery recoveryDeliveryEncrypter
	NewID    func() (string, error)
	Now      func() time.Time
	TTL      time.Duration
}

type ActivationTokenFactory struct{ dependencies ActivationFactoryDependencies }

func NewActivationTokenFactory(dependencies ActivationFactoryDependencies) (*ActivationTokenFactory, error) {
	if dependencies.Tokens == nil || dependencies.Delivery == nil || dependencies.NewID == nil ||
		dependencies.Now == nil || dependencies.TTL <= 0 {
		return nil, ErrInvalidActivationFactory
	}
	return &ActivationTokenFactory{dependencies: dependencies}, nil
}

func (factory *ActivationTokenFactory) Prepare(
	userID string,
	email string,
	origin string,
) (PreparedActivation, error) {
	if factory == nil || strings.TrimSpace(userID) == "" ||
		strings.TrimSpace(email) == "" || !validActivationOrigin(origin) {
		return PreparedActivation{}, ErrInvalidActivationFactory
	}
	tokenID, err := factory.dependencies.NewID()
	if err != nil || strings.TrimSpace(tokenID) == "" {
		return PreparedActivation{}, ErrInvalidActivationFactory
	}
	token, err := factory.dependencies.Tokens.Generate(
		string(identitydomain.OneTimeTokenPurposeUserActivation), tokenID, userID,
	)
	if err != nil {
		return PreparedActivation{}, ErrInvalidActivationFactory
	}
	now := factory.dependencies.Now().UTC()
	if now.IsZero() || len(token.Raw) == 0 || token.HashVersion != platformcrypto.BoundTokenHashVersion || token.HashKeyVersion < 1 {
		return PreparedActivation{}, ErrInvalidActivationFactory
	}
	expiresAt := now.Add(factory.dependencies.TTL)
	payload, err := json.Marshal(struct {
		Recipient string `json:"recipient"`
		Token     string `json:"token"`
	}{Recipient: email, Token: token.Raw})
	if err != nil {
		return PreparedActivation{}, ErrInvalidActivationFactory
	}
	envelope, err := factory.dependencies.Delivery.Encrypt(
		payload, activationDeliveryAssociatedData(tokenID, userID),
	)
	if err != nil {
		return PreparedActivation{}, ErrInvalidActivationFactory
	}
	activation := identitydomain.OneTimeToken{
		ID: tokenID, UserID: userID,
		Purpose:     identitydomain.OneTimeTokenPurposeUserActivation,
		TokenHash:   identitydomain.TokenHash(token.Hash),
		HashVersion: token.HashVersion, HashKeyVersion: token.HashKeyVersion,
		ExpiresAt: expiresAt, CreatedAt: now,
	}
	delivery := identitydomain.EncryptedTokenDelivery{
		TokenID: tokenID, KeyVersion: envelope.KeyVersion,
		Nonce:      append([]byte(nil), envelope.Nonce...),
		Ciphertext: append([]byte(nil), envelope.Ciphertext...),
		ExpiresAt:  expiresAt, CreatedAt: now,
	}
	message := platformmail.Message{
		To: email, Subject: "Set your password",
		Text: "Set your password and verify your email: " + strings.TrimRight(origin, "/") +
			"/identity/activate?token=" + url.QueryEscape(token.Raw),
	}
	return PreparedActivation{Token: activation, Delivery: delivery, Message: message}, nil
}

func activationDeliveryAssociatedData(tokenID, userID string) []byte {
	return []byte(strings.Join(
		[]string{"identity.user-activation-delivery.v1", tokenID, userID}, "\x00",
	))
}

func validActivationOrigin(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") &&
		parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" && !parsed.ForceQuery &&
		parsed.Fragment == ""
}

var _ activationPreparer = (*ActivationTokenFactory)(nil)
