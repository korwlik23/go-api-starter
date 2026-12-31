package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Signatures follow https://www.standardwebhooks.com, so receivers can verify
// them with an existing library.
const (
	SecretBytes      = 32
	secretPrefix     = "whsec_"
	signatureVersion = "v1,"
)

var ErrInvalidSecret = errors.New("webhooks: invalid signing secret")

// NewSecret formats random bytes as the signing secret a receiver stores.
func NewSecret(random []byte) (string, error) {
	if len(random) != SecretBytes {
		return "", ErrInvalidSecret
	}
	return secretPrefix + base64.StdEncoding.EncodeToString(random), nil
}

// Sign covers the id and the time as well as the body, so a receiver can refuse
// a repeated or old request.
func Sign(secret, id string, at time.Time, body []byte) (string, error) {
	encoded, found := strings.CutPrefix(secret, secretPrefix)
	if !found {
		return "", ErrInvalidSecret
	}
	key, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(key) != SecretBytes {
		return "", ErrInvalidSecret
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(id + "." + strconv.FormatInt(at.Unix(), 10) + "."))
	_, _ = mac.Write(body)
	return signatureVersion + base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}
