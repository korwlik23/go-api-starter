package signer

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	josejwt "github.com/go-jose/go-jose/v4/jwt"
	"github.com/korwlik23/go-api-starter/internal/modules/jwt/domain"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/stretchr/testify/require"
)

const api = "https://api.example.com"

var now = time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)

func seed(value byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{value}, 32))
}

func newTestSigner(t *testing.T, active int64, keys, issuer string) *Signer {
	t.Helper()

	keyring, err := config.ParseJWTKeyring(active, keys)
	require.NoError(t, err)
	signer, err := New(keyring, issuer)
	require.NoError(t, err)
	return signer
}

var token = domain.Token{ID: "id", UserID: "user", AuthorizationVersion: 2, Scopes: []string{"a.a.read.own", "b.b.read.own"}, IssuedAt: now, ExpiresAt: now.Add(domain.Lifetime)}

func TestATokenSurvivesKeyRotationUntilItExpires(t *testing.T) {
	before := newTestSigner(t, 1, "1:"+seed(1), api)
	raw, err := before.Sign(token)
	require.NoError(t, err)
	after := newTestSigner(t, 2, "1:"+seed(1)+",2:"+seed(2), api)
	read, err := after.Verify(raw, now.Add(14*time.Minute))
	require.NoError(t, err)
	require.Equal(t, token, read)
	_, err = after.Verify(raw, now.Add(16*time.Minute))
	require.ErrorIs(t, err, ErrInvalidToken)
	_, err = newTestSigner(t, 2, "2:"+seed(2), api).Verify(raw, now)
	require.ErrorIs(t, err, ErrInvalidToken, "the old key is gone")
	renewed, err := after.Sign(token)
	require.NoError(t, err)
	_, err = before.Verify(renewed, now)
	require.ErrorIs(t, err, ErrInvalidToken)
}

func TestPublishedKeysArePublicAndVerifyTokens(t *testing.T) {
	signer := newTestSigner(t, 2, "1:"+seed(1)+",2:"+seed(2), api)
	published, err := json.Marshal(signer.PublicKeys())
	require.NoError(t, err)
	require.NotContains(t, string(published), `"d"`)
	var keys jose.JSONWebKeySet
	require.NoError(t, json.Unmarshal(published, &keys))
	require.Len(t, keys.Keys, 2)
	raw, err := signer.Sign(token)
	require.NoError(t, err)
	parsed, err := josejwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.EdDSA})
	require.NoError(t, err)
	var standard josejwt.Claims
	require.NoError(t, parsed.Claims(keys.Key(parsed.Headers[0].KeyID)[0], &standard))
	require.Equal(t, "user", standard.Subject)
}

func TestForeignTokensAreRefused(t *testing.T) {
	signer := newTestSigner(t, 1, "1:"+seed(1), api)
	good, err := signer.Sign(token)
	require.NoError(t, err)
	sign := func(algorithm jose.SignatureAlgorithm, key any, kind jose.ContentType) string {
		other, err := jose.NewSigner(jose.SigningKey{Algorithm: algorithm, Key: key}, (&jose.SignerOptions{}).WithType(kind).WithHeader("kid", "1"))
		require.NoError(t, err)
		raw, err := josejwt.Signed(other).Claims(claims{Claims: josejwt.Claims{
			Issuer: api, Audience: josejwt.Audience{api}, Subject: "user", IssuedAt: josejwt.NewNumericDate(now), Expiry: josejwt.NewNumericDate(now.Add(time.Hour)),
		}, Scope: "a.a.read.own", Version: 2}).Serialize()
		require.NoError(t, err)
		return raw
	}
	own := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32))
	_, err = signer.Verify(sign(jose.EdDSA, own, tokenType), now)
	require.NoError(t, err)
	elsewhere, err := newTestSigner(t, 1, "1:"+seed(1), "https://other.example.com").Sign(token)
	require.NoError(t, err)
	for name, raw := range map[string]string{
		"another key":           sign(jose.EdDSA, ed25519.NewKeyFromSeed(bytes.Repeat([]byte{9}, 32)), tokenType),
		"another kind of token": sign(jose.EdDSA, own, "JWT"),
		"hmac with public key":  sign(jose.HS256, []byte(own.Public().(ed25519.PublicKey)), tokenType),
		"another issuer":        elsewhere,
		"no signature":          good[:len(good)-86],
		"none":                  base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","kid":"1","typ":"at+jwt"}`)) + ".e30.",
		"nonsense":              "a.b.c",
	} {
		_, err := signer.Verify(raw, now)
		require.ErrorIs(t, err, ErrInvalidToken, name)
	}
	_, err = signer.Verify(good, now.Add(-time.Minute))
	require.ErrorIs(t, err, ErrInvalidToken, "not valid yet")
}
