package session

import (
	"context"
	"errors"
	"testing"
	"time"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
	"github.com/stretchr/testify/require"
)

func TestReissueCSRFReplacesTheHashOfTheLiveSession(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)
	hasher := &sessionTokenHasherStub{hash: [32]byte{0x42}}
	repository := &csrfReplacerSpy{replaced: true}
	useCase := newReissueCSRF(t, repository, hasher, now)

	token, err := useCase.Execute(context.Background(), "raw-session-token")

	require.NoError(t, err)
	require.Equal(t, "fresh-csrf", token)
	require.Equal(t, "raw-session-token", hasher.raw)
	require.Equal(t, identitydomain.TokenHash([32]byte{0x42}), repository.sessionHash)
	require.Equal(t, identitydomain.TokenHash([32]byte{0x07}), repository.csrfHash)
	require.Equal(t, now, repository.now)
}

func TestReissueCSRFReportsSessionNotFoundForDeadSessions(t *testing.T) {
	t.Parallel()

	useCase := newReissueCSRF(t, &csrfReplacerSpy{replaced: false}, &sessionTokenHasherStub{}, time.Now())

	_, err := useCase.Execute(context.Background(), "revoked-or-expired")

	require.ErrorIs(t, err, ports.ErrSessionNotFound)
}

func TestReissueCSRFRejectsMissingTokenWithoutTouchingStorage(t *testing.T) {
	t.Parallel()

	repository := &csrfReplacerSpy{}
	useCase := newReissueCSRF(t, repository, &sessionTokenHasherStub{}, time.Now())

	_, err := useCase.Execute(context.Background(), " ")

	require.ErrorIs(t, err, ErrMissingSessionToken)
	require.Zero(t, repository.calls)
}

func TestReissueCSRFPropagatesStorageErrors(t *testing.T) {
	t.Parallel()

	storageErr := errors.New("database unavailable")
	useCase := newReissueCSRF(t, &csrfReplacerSpy{err: storageErr}, &sessionTokenHasherStub{}, time.Now())

	_, err := useCase.Execute(context.Background(), "raw-session-token")

	require.ErrorIs(t, err, storageErr)
}

func TestNewReissueCSRFRejectsMissingDependencies(t *testing.T) {
	t.Parallel()

	_, err := NewReissueCSRF(ReissueCSRFDependencies{})

	require.ErrorIs(t, err, ErrInvalidCSRFReissue)
}

func newReissueCSRF(t *testing.T, repository *csrfReplacerSpy, hasher *sessionTokenHasherStub, now time.Time) *ReissueCSRF {
	t.Helper()
	useCase, err := NewReissueCSRF(ReissueCSRFDependencies{
		Repository:    repository,
		SessionTokens: hasher,
		CSRFTokens:    tokenGeneratorStub{token: platformcrypto.OpaqueToken{Raw: "fresh-csrf", Hash: [32]byte{0x07}}},
		Now:           func() time.Time { return now },
	})
	require.NoError(t, err)
	return useCase
}

type csrfReplacerSpy struct {
	replaced    bool
	err         error
	calls       int
	sessionHash identitydomain.TokenHash
	csrfHash    identitydomain.TokenHash
	now         time.Time
}

func (spy *csrfReplacerSpy) ReplaceCSRFTokenHash(
	_ context.Context,
	sessionHash identitydomain.TokenHash,
	csrfHash identitydomain.TokenHash,
	now time.Time,
) (bool, error) {
	spy.calls++
	spy.sessionHash, spy.csrfHash, spy.now = sessionHash, csrfHash, now
	return spy.replaced, spy.err
}
