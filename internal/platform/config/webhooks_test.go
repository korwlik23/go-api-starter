package config

import (
	"bytes"
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/require"
)

func webhookKeys(value byte) string {
	return "1:" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{value}, 32))
}

func TestWebhookKeysAreRequiredOnlyWithTheModule(t *testing.T) {
	t.Parallel()

	cfg := Config{App: AppConfig{Environment: "production"}}
	require.NoError(t, validateWebhooksConfig(cfg))
	cfg.Modules.Enabled = []string{"webhooks"}
	require.ErrorContains(t, validateWebhooksConfig(cfg), "WEBHOOK_ENCRYPTION_KEYS_B64")
	cfg.Webhooks = WebhooksConfig{ActiveKeyVersion: 1, EncryptionKeys: webhookKeys(0x55)}
	require.ErrorContains(t, validateWebhooksConfig(cfg), "bundled example")
	cfg.Webhooks.EncryptionKeys = webhookKeys(0x56)
	require.NoError(t, validateWebhooksConfig(cfg))
	cfg.Webhooks.ActiveKeyVersion = 2
	require.ErrorIs(t, validateWebhooksConfig(cfg), ErrInvalidWebhookKeyring)
	cfg.Webhooks.ActiveKeyVersion = 1
	cfg.Session.TOTPActiveKeyVersion, cfg.Session.TOTPEncryptionKeys = 1, webhookKeys(0x56)
	require.ErrorContains(t, validateWebhooksConfig(cfg), "distinct")
}
