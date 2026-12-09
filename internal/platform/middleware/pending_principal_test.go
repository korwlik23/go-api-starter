package middleware

import (
	"context"
	nethttp "net/http"
	"net/http/httptest"
	"testing"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/stretchr/testify/require"
)

func TestPendingPrincipalIsNotASessionUntilPromoted(t *testing.T) {
	t.Parallel()

	owner := "owner-id"
	ctx := WithPendingPrincipal(context.Background(), owner)

	_, hasSession := SessionFromContext(ctx)
	require.False(t, hasSession, "a machine credential must not look like a session to unguarded routes")

	promoted, ok := PromotePendingPrincipal(ctx)
	require.True(t, ok)
	session, hasSession := SessionFromContext(promoted)
	require.True(t, hasSession)
	require.Equal(t, identitydomain.SessionStateAuthenticated, session.State)
	require.Equal(t, owner, *session.UserID)
}

func TestPromoteWithoutPendingPrincipalDoesNothing(t *testing.T) {
	t.Parallel()

	_, ok := PromotePendingPrincipal(context.Background())
	require.False(t, ok)
}

func TestPromoteNeverReplacesARealSession(t *testing.T) {
	t.Parallel()

	user := "session-user"
	ctx := context.WithValue(context.Background(), sessionContextKey{}, identitydomain.Session{
		State: identitydomain.SessionStateAuthenticated, UserID: &user,
	})
	ctx = WithPendingPrincipal(ctx, "owner-id")

	_, ok := PromotePendingPrincipal(ctx)
	require.False(t, ok)
}

func TestBearerTokenReadsOnlyOneBearerAuthorizationHeader(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		headers []string
		token   string
		ok      bool
	}{
		"bearer":         {headers: []string{"Bearer ak_abcdefgh_secret"}, token: "ak_abcdefgh_secret", ok: true},
		"case":           {headers: []string{"bearer ak_abcdefgh_secret"}, token: "ak_abcdefgh_secret", ok: true},
		"missing":        {},
		"basic":          {headers: []string{"Basic dXNlcjpwYXNz"}},
		"empty":          {headers: []string{"Bearer "}},
		"two headers":    {headers: []string{"Bearer a", "Bearer b"}},
		"embedded space": {headers: []string{"Bearer a b"}},
	} {
		request := httptest.NewRequest(nethttp.MethodGet, "/", nil)
		for _, header := range testCase.headers {
			request.Header.Add("Authorization", header)
		}
		token, ok := BearerToken(request)
		require.Equal(t, testCase.ok, ok, name)
		require.Equal(t, testCase.token, token, name)
	}
}
