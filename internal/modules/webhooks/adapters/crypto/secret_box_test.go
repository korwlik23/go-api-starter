package crypto

import (
	"bytes"
	"encoding/base64"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/platform/config"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	"github.com/stretchr/testify/require"
)

func TestSecretsAreEncryptedAndBoundToTheirEndpoint(t *testing.T) {
	t.Parallel()

	keyring, err := config.ParseWebhookKeyring(1, "1:"+base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)))
	require.NoError(t, err)
	cipher, err := platformcrypto.NewEnvelopeCipher(keyring)
	require.NoError(t, err)
	box, err := NewSecretBox(cipher)
	require.NoError(t, err)

	sealed, err := box.Seal("endpoint-1", "plain-value")
	require.NoError(t, err)
	require.NotContains(t, string(sealed.Ciphertext), "plain-value")
	opened, err := box.Open("endpoint-1", sealed)
	require.NoError(t, err)
	require.Equal(t, "plain-value", opened)
	_, err = box.Open("endpoint-2", sealed)
	require.Error(t, err)
}
