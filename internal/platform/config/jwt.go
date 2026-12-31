package config

import (
	"bytes"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
)

var ErrInvalidJWTKeyring = errors.New("invalid access token signing keyring")

// JWTConfig is needed only while the jwt module is enabled. Each key is the
// 32-byte seed of an Ed25519 key; its version becomes the key id of tokens.
type JWTConfig struct {
	ActiveKeyVersion int64
	SigningKeys      string
}

type JWTKeyring struct {
	versionedKeyring
}

func ParseJWTKeyring(activeVersion int64, serialized string) (JWTKeyring, error) {
	keyring, err := parseVersionedKeyring(activeVersion, serialized)
	if err != nil {
		return JWTKeyring{}, ErrInvalidJWTKeyring
	}
	return JWTKeyring{versionedKeyring: keyring}, nil
}

// Versions lists every key, so verification and the published keys cover the
// ones that were active before.
func (keyring JWTKeyring) Versions() []int64 {
	versions := make([]int64, 0, len(keyring.keys))
	for version := range keyring.keys {
		versions = append(versions, version)
	}
	slices.Sort(versions)
	return versions
}

func validateJWTConfig(cfg Config) error {
	if !slices.Contains(cfg.Modules.Enabled, "jwt") {
		return nil
	}
	const key = "JWT_SIGNING_KEYS_B64"
	serialized := strings.TrimSpace(cfg.JWT.SigningKeys)
	if serialized == "" {
		return missingKeyError(key)
	}
	example := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x66}, 32))
	if !allowsBundledExampleSecrets(cfg.App.Environment) && strings.Contains(serialized, example) {
		return invalidKeyError(key, "must not use a bundled example value outside development or test")
	}
	keyring, err := ParseJWTKeyring(cfg.JWT.ActiveKeyVersion, serialized)
	if err != nil {
		return err
	}
	for _, version := range keyring.Versions() {
		signing, _ := keyring.Key(version)
		encoded := base64.StdEncoding.EncodeToString(signing)
		for _, other := range []string{
			cfg.Session.TOTPEncryptionKeys, cfg.Authentication.Recovery.TokenHMACKeys,
			cfg.Authentication.Recovery.DeliveryEncryptionKeys, cfg.Authentication.Recovery.CodeHMACKeys,
			cfg.Webhooks.EncryptionKeys,
		} {
			if strings.Contains(other, encoded) {
				return invalidKeyError(key, "must be distinct from the other keyrings")
			}
		}
	}
	return nil
}
