// Package domain holds the API key rules: token format, scope limits and the
// lifecycle (usable, expired, revoked). It has no storage or HTTP knowledge.
package domain

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	authorizationdomain "github.com/korwlik23/go-api-starter/internal/modules/authorization/domain"
)

const (
	tokenMarker     = "ak_"
	maxSecretLength = 128
	maxNameLength   = 100
	// MaxScopes matches the maxItems of APIKeyCreateRequest.scopes.
	MaxScopes = 64
	// MaxLifetime caps how far ahead an expiry may be set.
	MaxLifetime = 366 * 24 * time.Hour
)

var (
	ErrMalformedToken = errors.New("api_keys: malformed token")
	ErrInvalidKey     = errors.New("api_keys: invalid key")
	ErrKeyExpired     = errors.New("api_keys: key expired")
	ErrKeyRevoked     = errors.New("api_keys: key revoked")
)

var prefixPattern = regexp.MustCompile(`^[a-z0-9]{8}$`)

// deniedScopeModules are modules whose permissions an API key may never carry:
// a key must not manage users, accounts, permissions or other keys, because
// there is no interactive re-authentication to protect those actions.
var deniedScopeModules = []string{"identity", "authorization", "accounts", "api_keys"}

type APIKey struct {
	ID          string
	AccountID   string
	OwnerUserID string
	Name        string
	Prefix      string
	SecretHash  [32]byte
	Scopes      []string
	ExpiresAt   *time.Time
	RevokedAt   *time.Time
	LastUsedAt  *time.Time
	CreatedAt   time.Time
}

type NewKeyInput struct {
	ID          string
	AccountID   string
	OwnerUserID string
	Name        string
	Prefix      string
	SecretHash  [32]byte
	Scopes      []string
	ExpiresAt   *time.Time
	Now         time.Time
}

func NewKey(input NewKeyInput) (APIKey, error) {
	name := strings.TrimSpace(input.Name)
	if strings.TrimSpace(input.ID) == "" ||
		strings.TrimSpace(input.AccountID) == "" ||
		strings.TrimSpace(input.OwnerUserID) == "" ||
		name == "" || utf8.RuneCountInString(name) > maxNameLength ||
		!prefixPattern.MatchString(input.Prefix) ||
		input.SecretHash == [32]byte{} {
		return APIKey{}, ErrInvalidKey
	}
	scopes, err := NormalizeScopes(input.Scopes)
	if err != nil {
		return APIKey{}, err
	}
	if input.ExpiresAt != nil &&
		(!input.ExpiresAt.After(input.Now) || input.ExpiresAt.After(input.Now.Add(MaxLifetime))) {
		return APIKey{}, ErrInvalidKey
	}
	return APIKey{
		ID: input.ID, AccountID: input.AccountID, OwnerUserID: input.OwnerUserID,
		Name: name, Prefix: input.Prefix, SecretHash: input.SecretHash,
		Scopes: scopes, ExpiresAt: input.ExpiresAt, CreatedAt: input.Now,
	}, nil
}

// NormalizeScopes validates permission keys, rejects denied modules, and
// returns them sorted without duplicates.
func NormalizeScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 || len(scopes) > MaxScopes {
		return nil, ErrInvalidKey
	}
	result := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		if _, err := authorizationdomain.ParsePermissionKey(scope); err != nil {
			return nil, ErrInvalidKey
		}
		module, _, _ := strings.Cut(scope, ".")
		if slices.Contains(deniedScopeModules, module) {
			return nil, ErrInvalidKey
		}
		result = append(result, scope)
	}
	slices.Sort(result)
	return slices.Compact(result), nil
}

func (key APIKey) UsableAt(now time.Time) error {
	if key.RevokedAt != nil {
		return ErrKeyRevoked
	}
	if key.ExpiresAt != nil && !now.Before(*key.ExpiresAt) {
		return ErrKeyExpired
	}
	return nil
}

// Revoke marks the key revoked; revoking again keeps the first time.
func (key APIKey) Revoke(now time.Time) APIKey {
	if key.RevokedAt == nil {
		revokedAt := now
		key.RevokedAt = &revokedAt
	}
	return key
}

func (key APIKey) Allows(permission string) bool {
	return slices.Contains(key.Scopes, permission)
}

func FormatToken(prefix string, secret string) string {
	return tokenMarker + prefix + "_" + secret
}

// ParseToken splits "ak_<prefix>_<secret>". The secret may itself contain "_".
func ParseToken(raw string) (prefix string, secret string, err error) {
	rest, found := strings.CutPrefix(raw, tokenMarker)
	if !found {
		return "", "", ErrMalformedToken
	}
	prefix, secret, found = strings.Cut(rest, "_")
	if !found || !prefixPattern.MatchString(prefix) || secret == "" || len(secret) > maxSecretLength {
		return "", "", ErrMalformedToken
	}
	return prefix, secret, nil
}
