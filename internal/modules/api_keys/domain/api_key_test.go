package domain

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var now = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

func TestParseTokenSplitsPrefixAndSecret(t *testing.T) {
	t.Parallel()

	prefix, secret, err := ParseToken("ak_ab12cd34_se_cr-et")
	require.NoError(t, err)
	require.Equal(t, "ab12cd34", prefix)
	require.Equal(t, "se_cr-et", secret)

	for _, raw := range []string{
		"", "ak_", "ak__secret", "ak_ab12cd34_", "xx_ab12cd34_secret",
		"ak_AB12CD34_secret", "ak_ab12_secret", "ak_ab12cd34secret",
		"ak_ab12cd34_" + strings.Repeat("s", 200),
	} {
		_, _, err := ParseToken(raw)
		require.ErrorIs(t, err, ErrMalformedToken, raw)
	}
}

func TestFormatTokenRoundTrips(t *testing.T) {
	t.Parallel()

	raw := FormatToken("ab12cd34", "secret-value")
	require.Equal(t, "ak_ab12cd34_secret-value", raw)
	prefix, secret, err := ParseToken(raw)
	require.NoError(t, err)
	require.Equal(t, "ab12cd34", prefix)
	require.Equal(t, "secret-value", secret)
}

func TestNewKeyValidatesInput(t *testing.T) {
	t.Parallel()

	valid := func() NewKeyInput {
		expires := now.Add(30 * 24 * time.Hour)
		return NewKeyInput{
			ID: "key-1", AccountID: "acc-1", OwnerUserID: "user-1",
			Name: "  CI deploy  ", Prefix: "ab12cd34", SecretHash: [32]byte{1},
			Scopes:    []string{"publishing.pages.read.own", "media.assets.read.own", "publishing.pages.read.own"},
			ExpiresAt: &expires, Now: now,
		}
	}
	key, err := NewKey(valid())
	require.NoError(t, err)
	require.Equal(t, "CI deploy", key.Name)
	require.Equal(t, []string{"media.assets.read.own", "publishing.pages.read.own"}, key.Scopes)
	require.Equal(t, now, key.CreatedAt)

	tests := map[string]func(*NewKeyInput){
		"empty name":      func(in *NewKeyInput) { in.Name = "  " },
		"long name":       func(in *NewKeyInput) { in.Name = strings.Repeat("n", 101) },
		"no scopes":       func(in *NewKeyInput) { in.Scopes = nil },
		"bad scope":       func(in *NewKeyInput) { in.Scopes = []string{"not a key"} },
		"identity scope":  func(in *NewKeyInput) { in.Scopes = []string{"identity.users.read.system"} },
		"authz scope":     func(in *NewKeyInput) { in.Scopes = []string{"authorization.roles.manage.system"} },
		"accounts scope":  func(in *NewKeyInput) { in.Scopes = []string{"accounts.memberships.manage.system"} },
		"api_keys scope":  func(in *NewKeyInput) { in.Scopes = []string{"api_keys.keys.manage.own"} },
		"past expiry":     func(in *NewKeyInput) { past := now.Add(-time.Minute); in.ExpiresAt = &past },
		"expiry too far":  func(in *NewKeyInput) { far := now.Add(MaxLifetime + time.Hour); in.ExpiresAt = &far },
		"missing owner":   func(in *NewKeyInput) { in.OwnerUserID = "" },
		"missing account": func(in *NewKeyInput) { in.AccountID = "" },
		"bad prefix":      func(in *NewKeyInput) { in.Prefix = "AB" },
		"empty hash":      func(in *NewKeyInput) { in.SecretHash = [32]byte{} },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			input := valid()
			mutate(&input)
			_, err := NewKey(input)
			require.ErrorIs(t, err, ErrInvalidKey)
		})
	}
}

func TestNewKeyWithoutExpiryNeverExpires(t *testing.T) {
	t.Parallel()

	key, err := NewKey(NewKeyInput{
		ID: "key-1", AccountID: "acc-1", OwnerUserID: "user-1", Name: "n",
		Prefix: "ab12cd34", SecretHash: [32]byte{1},
		Scopes: []string{"media.assets.read.own"}, Now: now,
	})
	require.NoError(t, err)
	require.NoError(t, key.UsableAt(now.Add(10*365*24*time.Hour)))
}

func TestKeyUsability(t *testing.T) {
	t.Parallel()

	expires := now.Add(time.Hour)
	key := APIKey{ExpiresAt: &expires}
	require.NoError(t, key.UsableAt(now))
	require.ErrorIs(t, key.UsableAt(expires), ErrKeyExpired)

	revoked := now
	key.RevokedAt = &revoked
	require.ErrorIs(t, key.UsableAt(now), ErrKeyRevoked)
}

func TestRevokeIsIdempotentAndKeepsFirstTime(t *testing.T) {
	t.Parallel()

	key := APIKey{}
	first := key.Revoke(now)
	require.Equal(t, now, *first.RevokedAt)
	second := first.Revoke(now.Add(time.Hour))
	require.Equal(t, now, *second.RevokedAt)
}

func TestKeyAllowsOnlyItsScopes(t *testing.T) {
	t.Parallel()

	key := APIKey{Scopes: []string{"media.assets.read.own"}}
	require.True(t, key.Allows("media.assets.read.own"))
	require.False(t, key.Allows("media.assets.write.own"))
}

func TestNormalizeScopesCapsTheScopeCount(t *testing.T) {
	scopes := make([]string, MaxScopes+1)
	for index := range scopes {
		scopes[index] = "cms.resource" + strconv.Itoa(index) + ".read.any"
	}
	_, err := NormalizeScopes(scopes)
	require.ErrorIs(t, err, ErrInvalidKey)

	_, err = NormalizeScopes(scopes[:MaxScopes])
	require.NoError(t, err)
}
