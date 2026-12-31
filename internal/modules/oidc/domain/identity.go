// Package domain holds who a provider says somebody is and who that is here.
package domain

import (
	"errors"
	"time"
)

var ErrInvalidSubject = errors.New("oidc: invalid subject")

// Identity links one person at a provider to one user.
type Identity struct {
	ID          string
	UserID      string
	Provider    string
	Issuer      string
	Subject     string
	CreatedAt   time.Time
	LastLoginAt *time.Time
}

// Claims are the checked statements of an ID token.
type Claims struct {
	Issuer        string
	Subject       string
	Email         string
	EmailVerified bool
}

// ValidSubject follows the specification: at most 255 ASCII characters. Spaces
// and control characters are refused too, as they only appear by mistake.
func ValidSubject(subject string) bool {
	if subject == "" || len(subject) > 255 {
		return false
	}
	for _, character := range []byte(subject) {
		if character <= ' ' || character > '~' {
			return false
		}
	}
	return true
}
