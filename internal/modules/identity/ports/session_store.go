package ports

import (
	"context"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
)

// SessionWriter changes sessions as one step of a larger change, such as
// completing MFA or disabling a user. Callers run it before their database
// transaction commits, so a session store failure undoes the whole change.
// A store outside the database cannot take part in the rollback: if a later
// step fails, the worst case is a user who has to sign in again.
type SessionWriter interface {
	SessionCreator
	// ReplacePending swaps a live MFA-pending session for its replacement. It
	// reports false when the pending session is no longer there.
	ReplacePending(ctx context.Context, pendingHash domain.TokenHash, replacement domain.Session) (bool, error)
	RevokeByUser(ctx context.Context, userID string, revokedAt time.Time) error
}

// SessionStore is everything the API needs from the place sessions live in.
//
// Revoking sessions is not what keeps a disabled user out: every request also
// compares the session with users.authorization_version in the database.
type SessionStore interface {
	SessionRepository
	SessionRotator
	SessionCSRFReplacer
	SessionManagementRepository
	SessionWriter
}
