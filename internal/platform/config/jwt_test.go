package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSigningKeysAreRequiredOnlyWithTheModule(t *testing.T) {
	t.Parallel()

	cfg := Config{App: AppConfig{Environment: "production"}}
	require.NoError(t, validateJWTConfig(cfg))
	cfg.Modules.Enabled = []string{"jwt"}
	require.ErrorContains(t, validateJWTConfig(cfg), "JWT_SIGNING_KEYS_B64")
	cfg.JWT = JWTConfig{ActiveKeyVersion: 1, SigningKeys: webhookKeys(0x66)}
	require.ErrorContains(t, validateJWTConfig(cfg), "bundled example")
	cfg.JWT.SigningKeys = webhookKeys(0x67)
	require.NoError(t, validateJWTConfig(cfg))
	cfg.JWT.ActiveKeyVersion = 2
	require.ErrorIs(t, validateJWTConfig(cfg), ErrInvalidJWTKeyring)
	cfg.JWT.ActiveKeyVersion = 1
	cfg.Webhooks.EncryptionKeys = webhookKeys(0x67)
	require.ErrorContains(t, validateJWTConfig(cfg), "distinct")
}
