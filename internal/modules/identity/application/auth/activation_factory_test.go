package auth

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	"github.com/stretchr/testify/require"
)

func TestActivationFactoryStoresOnlyHashAndEncryptsDelivery(t *testing.T) {
	codec, err := platformcrypto.NewBoundTokenCodec(activationTestKeyring{
		active: 1, keys: map[int64][]byte{1: bytes.Repeat([]byte{0x21}, 32)},
	})
	require.NoError(t, err)
	cipher, err := platformcrypto.NewEnvelopeCipher(activationTestKeyring{
		active: 2, keys: map[int64][]byte{2: bytes.Repeat([]byte{0x42}, 32)},
	})
	require.NoError(t, err)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	factory, err := NewActivationTokenFactory(ActivationFactoryDependencies{
		Tokens: codec, Delivery: cipher,
		NewID: func() (string, error) { return "018f1f64-7b2a-7c10-8bf2-3c40d5f67585", nil },
		Now:   func() time.Time { return now }, TTL: time.Hour,
	})
	require.NoError(t, err)
	prepared, err := factory.Prepare(
		"018f1f64-7b2a-7c10-8bf2-3c40d5f67586", "person@example.test", "https://site.example.test",
	)
	require.NoError(t, err)
	linkToken, err := url.QueryUnescape(prepared.Message.Text[strings.LastIndex(prepared.Message.Text, "token=")+len("token="):])
	require.NoError(t, err)
	parsedID, ok := codec.Parse(linkToken)
	if !ok {
		t.Fatal("activation link token could not be parsed")
	}
	require.Equal(t, prepared.Token.ID, parsedID)
	require.Equal(t, identitydomain.OneTimeTokenPurposeUserActivation, prepared.Token.Purpose)
	require.Equal(t, int16(platformcrypto.BoundTokenHashVersion), prepared.Token.HashVersion)
	require.NotEmpty(t, prepared.Token.TokenHash)
	require.NotContains(t, string(prepared.Token.TokenHash[:]), linkToken)

	plaintext, err := cipher.Decrypt(platformcrypto.Envelope{
		KeyVersion: prepared.Delivery.KeyVersion,
		Nonce:      prepared.Delivery.Nonce,
		Ciphertext: prepared.Delivery.Ciphertext,
	}, activationDeliveryAssociatedData(prepared.Token.ID, prepared.Token.UserID))
	require.NoError(t, err)
	var payload struct {
		Recipient string `json:"recipient"`
		Token     string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(plaintext, &payload))
	require.Equal(t, "person@example.test", payload.Recipient)
	require.NotContains(t, string(prepared.Delivery.Ciphertext), payload.Token)
	require.NotContains(t, string(prepared.Delivery.Ciphertext), payload.Recipient)
	require.Equal(t, linkToken, payload.Token)
	require.True(t, codec.Matches(
		string(identitydomain.OneTimeTokenPurposeUserActivation), prepared.Token.ID,
		prepared.Token.UserID, payload.Token, prepared.Token.HashKeyVersion,
		[32]byte(prepared.Token.TokenHash),
	))
}

type activationTestKeyring struct {
	active int64
	keys   map[int64][]byte
}

func (keyring activationTestKeyring) Active() (int64, []byte) {
	return keyring.active, keyring.keys[keyring.active]
}

func (keyring activationTestKeyring) Key(version int64) ([]byte, bool) {
	key, ok := keyring.keys[version]
	return key, ok
}
