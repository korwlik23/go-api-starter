package session

import (
	"context"
	"errors"
	"strings"
	"time"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
)

var ErrInvalidCSRFReissue = errors.New("invalid CSRF reissue dependencies")

type csrfTokenReplacer interface {
	ReplaceCSRFTokenHash(
		ctx context.Context,
		sessionHash identitydomain.TokenHash,
		csrfHash identitydomain.TokenHash,
		now time.Time,
	) (bool, error)
}

type ReissueCSRFDependencies struct {
	Repository    csrfTokenReplacer
	SessionTokens sessionTokenHasher
	CSRFTokens    tokenGenerator
	Now           func() time.Time
}

// ReissueCSRF gives the holder of a live session a fresh CSRF token. The
// server keeps only token hashes, so a client that lost its copy (a page
// reload) cannot read the old one back; it gets a new one instead. Any earlier
// token for the session stops working.
type ReissueCSRF struct {
	dependencies ReissueCSRFDependencies
}

func NewReissueCSRF(dependencies ReissueCSRFDependencies) (*ReissueCSRF, error) {
	if dependencies.Repository == nil ||
		dependencies.SessionTokens == nil ||
		dependencies.CSRFTokens == nil ||
		dependencies.Now == nil {
		return nil, ErrInvalidCSRFReissue
	}
	return &ReissueCSRF{dependencies: dependencies}, nil
}

// Execute returns ports.ErrSessionNotFound when the token names no live session.
func (useCase *ReissueCSRF) Execute(ctx context.Context, rawSessionToken string) (string, error) {
	if strings.TrimSpace(rawSessionToken) == "" {
		return "", ErrMissingSessionToken
	}
	csrfToken, err := useCase.dependencies.CSRFTokens.Generate()
	if err != nil {
		return "", err
	}
	replaced, err := useCase.dependencies.Repository.ReplaceCSRFTokenHash(
		ctx,
		identitydomain.TokenHash(useCase.dependencies.SessionTokens.Hash(rawSessionToken)),
		identitydomain.TokenHash(csrfToken.Hash),
		useCase.dependencies.Now(),
	)
	if err != nil {
		return "", err
	}
	if !replaced {
		return "", ports.ErrSessionNotFound
	}
	return csrfToken.Raw, nil
}
