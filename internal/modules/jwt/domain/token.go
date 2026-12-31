// Package domain describes an access token.
package domain

import "time"

// Lifetime is short because a token cannot be taken back one by one.
const Lifetime = 15 * time.Minute

type Token struct {
	ID     string
	UserID string
	// AuthorizationVersion ends every token of a user at once: it changes with
	// the password and when the user is disabled, as it does for sessions.
	AuthorizationVersion int64
	Scopes               []string
	IssuedAt             time.Time
	ExpiresAt            time.Time
}
