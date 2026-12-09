// Package application holds the API key use cases: create, list, revoke and
// authenticate. Storage, audit and account lookups arrive as interfaces so
// the module imports no other module's internals.
package application

import (
	"context"
	"errors"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/crypto"
)

var (
	ErrInvalidDependencies = errors.New("api_keys: invalid dependencies")
	ErrInvalidRequest      = errors.New("api_keys: invalid request")
	// ErrScopeNotGranted means a requested scope is not one the creator holds.
	ErrScopeNotGranted = errors.New("api_keys: scope not granted to creator")
	// ErrUnauthenticated covers every reason a presented token is refused,
	// so callers cannot tell a wrong secret from a revoked key.
	ErrUnauthenticated = errors.New("api_keys: unauthenticated")
)

// GrantedPermissions lists the permission keys a user currently holds in an account.
type GrantedPermissions interface {
	GrantedPermissions(ctx context.Context, userID string, accountID string) ([]string, error)
}

// Owners reports where a key owner stands now.
type Owners interface {
	// CurrentAccount returns the owner's current account and whether the
	// owner may still act (not disabled or deleted).
	CurrentAccount(ctx context.Context, userID string) (accountID string, active bool, err error)
}

// Auditor appends audit events inside the caller's transaction.
type Auditor interface {
	RecordKeyEvent(ctx context.Context, event KeyAuditEvent) error
}

type KeyAuditEvent struct {
	Action      string // AuditKeyCreated or AuditKeyRevoked
	AccountID   string
	ActorUserID string
	RequestID   string
	KeyID       string
	Prefix      string
	Scopes      []string
}

const (
	// Audit actions allow no underscore, so the module ID is written "apikeys".
	AuditKeyCreated = "apikeys.key.created"
	AuditKeyRevoked = "apikeys.key.revoked"
)

// SecretCodec generates and checks key secrets (platform/crypto.TokenCodec).
type SecretCodec interface {
	Generate() (crypto.OpaqueToken, error)
	Matches(raw string, expected [32]byte) bool
}

type Clock func() time.Time
