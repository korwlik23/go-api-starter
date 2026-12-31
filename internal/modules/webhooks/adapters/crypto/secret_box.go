// Package crypto encrypts webhook signing secrets for storage.
package crypto

import (
	webhooksapp "github.com/korwlik23/go-api-starter/internal/modules/webhooks/application"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
)

const associatedDataPrefix = "webhooks.secret.v1:"

type SecretBox struct {
	cipher *platformcrypto.EnvelopeCipher
}

func NewSecretBox(cipher *platformcrypto.EnvelopeCipher) (*SecretBox, error) {
	if cipher == nil {
		return nil, webhooksapp.ErrInvalidDependencies
	}
	return &SecretBox{cipher: cipher}, nil
}

func (box *SecretBox) Seal(endpointID, secret string) (domain.SealedSecret, error) {
	envelope, err := box.cipher.Encrypt([]byte(secret), []byte(associatedDataPrefix+endpointID))
	if err != nil {
		return domain.SealedSecret{}, err
	}
	return domain.SealedSecret(envelope), nil
}

func (box *SecretBox) Open(endpointID string, sealed domain.SealedSecret) (string, error) {
	plaintext, err := box.cipher.Decrypt(platformcrypto.Envelope(sealed), []byte(associatedDataPrefix+endpointID))
	return string(plaintext), err
}

var _ webhooksapp.Secrets = (*SecretBox)(nil)
