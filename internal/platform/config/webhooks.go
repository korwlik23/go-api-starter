package config

import (
	"bytes"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
)

var ErrInvalidWebhookKeyring = errors.New("invalid webhook secret encryption keyring")

// WebhooksConfig is needed only while the webhooks module is enabled.
type WebhooksConfig struct {
	ActiveKeyVersion int64
	EncryptionKeys   string
}

type WebhookKeyring struct {
	versionedKeyring
}

func ParseWebhookKeyring(activeVersion int64, serialized string) (WebhookKeyring, error) {
	keyring, err := parseVersionedKeyring(activeVersion, serialized)
	if err != nil {
		return WebhookKeyring{}, ErrInvalidWebhookKeyring
	}
	return WebhookKeyring{versionedKeyring: keyring}, nil
}

func validateWebhooksConfig(cfg Config) error {
	if !slices.Contains(cfg.Modules.Enabled, "webhooks") {
		return nil
	}
	const key = "WEBHOOK_ENCRYPTION_KEYS_B64"
	serialized := strings.TrimSpace(cfg.Webhooks.EncryptionKeys)
	if serialized == "" {
		return missingKeyError(key)
	}
	example := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x55}, 32))
	if !allowsBundledExampleSecrets(cfg.App.Environment) && strings.Contains(serialized, example) {
		return invalidKeyError(key, "must not use a bundled example value outside development or test")
	}
	keyring, err := ParseWebhookKeyring(cfg.Webhooks.ActiveKeyVersion, serialized)
	if err != nil {
		return err
	}
	_, active := keyring.Active()
	encoded := base64.StdEncoding.EncodeToString(active)
	for _, other := range []string{
		cfg.Session.TOTPEncryptionKeys, cfg.Authentication.Recovery.TokenHMACKeys,
		cfg.Authentication.Recovery.DeliveryEncryptionKeys, cfg.Authentication.Recovery.CodeHMACKeys,
	} {
		if strings.Contains(other, encoded) {
			return invalidKeyError(key, "must be distinct from the other keyrings")
		}
	}
	return nil
}
