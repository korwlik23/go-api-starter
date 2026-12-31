package app

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	"github.com/stretchr/testify/require"
)

// Every screen of Admin starts with one of these requests. The client checks
// each answer against the OpenAPI document.
func TestEveryAdminScreenGetsTheAnswerTheContractPromises(t *testing.T) {
	client, db := startCMS(t, "analytics", "api_keys", "feature_flags", "import_export", "search", "webhooks")
	page := client.createPage(t, "contract-check")

	var profile struct {
		UserID      string `json:"user_id"`
		DisplayName string `json:"display_name"`
		Timezone    string `json:"timezone"`
		Locale      string `json:"preferred_locale"`
		Version     int64  `json:"version"`
	}
	client.do(t, http.MethodGet, "/me/profile", nil, http.StatusOK, &profile)
	client.do(t, http.MethodPatch, "/me/profile", map[string]any{
		"display_name": "Contract Owner", "timezone": profile.Timezone, "preferred_locale": profile.Locale, "expected_version": profile.Version,
	}, http.StatusOK, &profile)
	require.Equal(t, "Contract Owner", profile.DisplayName)

	client.do(t, http.MethodPost, "/operations/jobs", map[string]any{"name": "contract.check", "payload": map[string]any{"a": 1}}, http.StatusCreated, nil)
	t.Cleanup(func() {
		require.NoError(t, db.Exec("DELETE FROM operation_jobs WHERE name = ?", "contract.check").Error)
	})

	owner, err := databaseid.Encode(db.Name(), profile.UserID)
	require.NoError(t, err)
	first, err := databaseid.Encode(db.Name(), "018f1f64-7b2a-7c10-8bf2-3c40d5f67a01")
	require.NoError(t, err)
	require.NoError(t, db.Table("notifications").Create(map[string]any{
		"id": first, "user_id": owner, "title": "Hello", "body": "Body", "kind": "info", "created_at": time.Now().UTC(),
	}).Error)
	t.Cleanup(func() { require.NoError(t, db.Exec("DELETE FROM notifications WHERE id = ?", first).Error) })
	var inbox struct {
		Items []struct {
			ID     string  `json:"id"`
			ReadAt *string `json:"read_at"`
		} `json:"items"`
	}
	client.do(t, http.MethodGet, "/notifications", nil, http.StatusOK, &inbox)
	require.Len(t, inbox.Items, 1)
	require.Nil(t, inbox.Items[0].ReadAt)
	client.do(t, http.MethodPatch, "/notifications/"+inbox.Items[0].ID+"/read", nil, http.StatusNoContent, nil)
	client.do(t, http.MethodPost, "/notifications/read-all", nil, http.StatusNoContent, nil)
	client.do(t, http.MethodGet, "/notifications", nil, http.StatusOK, &inbox)
	require.NotNil(t, inbox.Items[0].ReadAt)

	// A new installation has no SEO defaults; Admin shows an empty form.
	client.do(t, http.MethodGet, "/discoverability/seo?locale=en", nil, http.StatusNotFound, nil)

	var roles struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	client.do(t, http.MethodGet, "/authorization/roles", nil, http.StatusOK, &roles)
	require.NotEmpty(t, roles.Items)
	var account struct {
		ID string `json:"account_id"`
	}
	client.do(t, http.MethodGet, "/authorization/effective-permissions", nil, http.StatusOK, &account)

	for _, path := range []string{
		"/accounts/current", "/accounts/" + account.ID + "/memberships", "/analytics/report?days=7", "/api-keys", "/audit/events",
		"/auth/session", "/auth/sessions", "/authorization/roles/" + roles.Items[0].ID + "/assignments", "/authorization/roles/" + roles.Items[0].ID + "/permissions",
		"/discoverability/audits", "/discoverability/redirects", "/feature-flags", "/import-export/exports", "/import-export/imports",
		"/locales", "/locales/preferences", "/localization/catalog?locale=en&category=common", "/localization/catalog/export?locale=en&category=common", "/me/feature-flags",
		"/media/assets", "/navigation/menus?locale=en", "/operations/jobs", "/operations/modules",
		"/publishing/pages?locale=en", "/publishing/posts?locale=en", "/publishing/pages/" + page.ContentID + "?locale=en",
		"/publishing/content/" + page.ContentID + "/revisions?translation_id=" + page.TranslationID, "/publishing/schedules?content_id=" + page.ContentID,
		"/search/content?q=title&locale=en", "/search/index", "/settings", "/users", "/users/" + profile.UserID, "/webhooks",
	} {
		t.Run(path, func(t *testing.T) { client.do(t, http.MethodGet, path, nil, http.StatusOK, nil) })
	}
}

func TestEveryDocumentedEndpointExists(t *testing.T) {
	t.Setenv("RATE_LIMIT_BASELINE_CAPACITY", "1000")
	client, _ := startCMS(t, "analytics", "api_keys", "feature_flags", "import_export", "jwt", "oidc", "search", "webhooks")
	for _, surface := range []string{"admin", "public", "site-server"} {
		document, err := openapi3.NewLoader().LoadFromFile(filepath.Join("..", "..", "openapi", "dist", surface+".openapi.yaml"))
		require.NoError(t, err)
		for path, item := range document.Paths.Map() {
			for method := range item.Operations() {
				target := "/api/v1" + path
				if path == "/livez" || path == "/readyz" {
					target = path
				}
				request, err := http.NewRequestWithContext(t.Context(), method, "http://"+client.address+strings.NewReplacer("{", "", "}", "").Replace(target), nil)
				require.NoError(t, err)
				response, err := http.DefaultClient.Do(request)
				require.NoError(t, err)
				body, err := io.ReadAll(response.Body)
				require.NoError(t, err)
				require.NoError(t, response.Body.Close())
				require.NotEqual(t, http.StatusTooManyRequests, response.StatusCode, "raise the limit of this test")
				require.NotEqual(t, "404 page not found", string(body), "%s %s", method, path)
			}
		}
	}
}
