package app

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type accessTokenBody struct {
	AccessToken string   `json:"access_token"`
	ExpiresIn   int      `json:"expires_in"`
	Scopes      []string `json:"scopes"`
}

// bearer calls the real API the way an app or a script does: no cookie, no CSRF token.
func (client *cmsClient) bearer(t *testing.T, method, path, credential, body string) *http.Response {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), method, "http://"+client.address+"/api/v1"+path, strings.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer "+credential)
	request.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Timeout: 15 * time.Second}).Do(request)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func TestAccessTokensWorkWithoutACookieAndStayNarrow(t *testing.T) {
	client, db := startCMS(t, "jwt", "api_keys")
	t.Cleanup(func() { require.NoError(t, db.Exec("DELETE FROM api_keys").Error) })

	var full accessTokenBody
	client.do(t, http.MethodPost, "/auth/tokens", map[string]any{}, http.StatusCreated, &full)
	require.Equal(t, 900, full.ExpiresIn)
	require.Contains(t, full.Scopes, "publishing.pages.write.own")
	require.NotContains(t, full.Scopes, "jwt.tokens.issue.own")
	require.Equal(t, http.StatusOK, client.bearer(t, http.MethodGet, "/publishing/pages?locale=en", full.AccessToken, "").StatusCode)

	// No renewing, no permanent credentials, no session-only screens.
	require.Equal(t, http.StatusForbidden, client.bearer(t, http.MethodPost, "/auth/tokens", full.AccessToken, "").StatusCode)
	require.Equal(t, http.StatusForbidden, client.bearer(t, http.MethodPost, "/api-keys", full.AccessToken, `{"name":"k","scopes":["publishing.pages.read.own"]}`).StatusCode)
	require.Equal(t, http.StatusUnauthorized, client.bearer(t, http.MethodGet, "/auth/session", full.AccessToken, "").StatusCode)

	var narrow accessTokenBody
	client.do(t, http.MethodPost, "/auth/tokens", map[string]any{"scopes": []string{"publishing.pages.read.own"}}, http.StatusCreated, &narrow)
	require.Equal(t, http.StatusOK, client.bearer(t, http.MethodGet, "/publishing/pages?locale=en", narrow.AccessToken, "").StatusCode)
	require.Equal(t, http.StatusForbidden, client.bearer(t, http.MethodGet, "/users", narrow.AccessToken, "").StatusCode)
	client.do(t, http.MethodPost, "/auth/tokens", map[string]any{"scopes": []string{"jwt.tokens.issue.own"}}, http.StatusForbidden, nil)

	changed := full.AccessToken[:len(full.AccessToken)-4] + "AAAA"
	refused := client.bearer(t, http.MethodGet, "/publishing/pages?locale=en", changed, "")
	require.Equal(t, http.StatusUnauthorized, refused.StatusCode)
	require.Contains(t, refused.Header.Get("WWW-Authenticate"), "invalid_token")

	// An API key passes on its own scopes at most, and only when allowed to.
	var key struct {
		Token string `json:"token"`
	}
	client.do(t, http.MethodPost, "/api-keys", map[string]any{"name": "cli", "scopes": []string{"jwt.tokens.issue.own", "publishing.pages.read.own"}}, http.StatusCreated, &key)
	issued := client.bearer(t, http.MethodPost, "/auth/tokens", key.Token, "")
	require.Equal(t, http.StatusCreated, issued.StatusCode)
	require.Equal(t, http.StatusForbidden, client.bearer(t, http.MethodPost, "/auth/tokens", key.Token, `{"scopes":["publishing.pages.write.own"]}`).StatusCode)

	// Whatever ends the sessions of a user ends the tokens too.
	require.NoError(t, db.Exec("UPDATE users SET authorization_version = authorization_version + 1").Error)
	require.Equal(t, http.StatusUnauthorized, client.bearer(t, http.MethodGet, "/publishing/pages?locale=en", full.AccessToken, "").StatusCode)
	require.Equal(t, http.StatusOK, client.bearer(t, http.MethodGet, "/auth/jwks", "", "").StatusCode)
}
