package domain

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSignFollowsStandardWebhooks(t *testing.T) {
	t.Parallel()

	key := bytes.Repeat([]byte{7}, SecretBytes)
	secret, err := NewSecret(key)
	require.NoError(t, err)
	require.Equal(t, "whsec_"+base64.StdEncoding.EncodeToString(key), secret)

	at := time.Unix(1_700_000_000, 0)
	body := []byte(`{"type":"content.published"}`)
	signature, err := Sign(secret, "event-1", at, body)
	require.NoError(t, err)

	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("event-1." + strconv.FormatInt(at.Unix(), 10) + "." + string(body)))
	require.Equal(t, "v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil)), signature)

	for name, changed := range map[string]func() (string, error){
		"id":   func() (string, error) { return Sign(secret, "event-2", at, body) },
		"time": func() (string, error) { return Sign(secret, "event-1", at.Add(time.Second), body) },
		"body": func() (string, error) { return Sign(secret, "event-1", at, append(body, ' ')) },
	} {
		other, err := changed()
		require.NoError(t, err, name)
		require.NotEqual(t, signature, other, name)
	}
}

func TestSecretsMustBeWellFormed(t *testing.T) {
	t.Parallel()

	_, err := NewSecret(make([]byte, SecretBytes-1))
	require.ErrorIs(t, err, ErrInvalidSecret)
	for _, secret := range []string{"", "whsec_", "whsec_!!!", strings.Repeat("a", 44)} {
		_, err := Sign(secret, "event-1", time.Now(), nil)
		require.ErrorIs(t, err, ErrInvalidSecret, secret)
	}
}
