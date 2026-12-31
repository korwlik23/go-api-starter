package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	"github.com/korwlik23/go-api-starter/tests/testsupport"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// cmsClient is a signed-in owner of the bootstrap account who talks to the
// real API over HTTP.
type cmsClient struct {
	address string
	csrf    string
	cookies map[string]string
}

type cmsContent struct {
	ContentID          string `json:"content_id"`
	TranslationID      string `json:"translation_id"`
	LocaleID           string `json:"locale_id"`
	Title              string `json:"title"`
	ContentStatus      string `json:"content_status"`
	TranslationStatus  string `json:"translation_status"`
	TranslationVersion int64  `json:"translation_version"`
}

func startCMS(t *testing.T, modules ...string) (*cmsClient, *gorm.DB) {
	t.Helper()

	if os.Getenv("RUN_DATABASE_INTEGRATION_TESTS") != "1" {
		t.Skip("database integration test is disabled")
	}
	overrides := map[string]string{
		"BOOTSTRAP_EMAIL": "owner@example.test", "BOOTSTRAP_PASSWORD": "correct horse battery staple",
		"BOOTSTRAP_ACCOUNT_SLUG": "personal", "BOOTSTRAP_ACCOUNT_ROLE_NAME": "Account Manager",
		"BOOTSTRAP_SYSTEM_ROLE_NAME": "System Manager",
	}
	base := matrixLookup(t, bootstrapIntegrationLookup(t), modules)
	lookup := func(key string) (string, bool) {
		if value, exists := overrides[key]; exists {
			return value, true
		}
		return base(key)
	}
	cfg, err := config.Load(lookup)
	require.NoError(t, err)
	require.NoError(t, testsupport.RequireDisposableDatabase(cfg, os.Getenv("ALLOW_TEST_DATABASE_RESET")))
	require.NoError(t, Migrate(t.Context(), lookup))
	_, err = RunBootstrap(t.Context(), lookup)
	require.NoError(t, err)

	db, err := database.Open(t.Context(), cfg.Database)
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	var account struct {
		ID databaseid.ID `gorm:"column:id"`
	}
	require.NoError(t, db.Table("accounts").Select("id").Where("slug = ?", overrides["BOOTSTRAP_ACCOUNT_SLUG"]).Take(&account).Error)
	overrides["PUBLIC_ACCOUNT_ID"] = account.ID.String()
	clean := func() {
		for _, table := range []string{
			"publishing_preview_tokens", "content_revisions", "publication_schedules", "workflow_events", "content_translations", "content_items", "outbox_events",
		} {
			require.NoError(t, db.Exec("DELETE FROM "+table).Error)
		}
	}
	clean()
	t.Cleanup(func() {
		clean()
		require.NoError(t, sqlDB.Close())
	})

	client := &cmsClient{address: startMatrixAPI(t, lookup), cookies: map[string]string{}}
	client.do(t, http.MethodGet, "/auth/csrf", nil, http.StatusOK, nil)
	client.do(t, http.MethodPost, "/auth/login", map[string]any{
		"email": overrides["BOOTSTRAP_EMAIL"], "password": overrides["BOOTSTRAP_PASSWORD"],
	}, http.StatusOK, nil)
	return client, db
}

func (client *cmsClient) do(t *testing.T, method, path string, body any, want int, result any) {
	t.Helper()

	payload, err := json.Marshal(body)
	require.NoError(t, err)
	request, err := http.NewRequestWithContext(t.Context(), method, "http://"+client.address+"/api/v1"+path, bytes.NewReader(payload))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	client.send(t, request, want, result)
}

// send adds the session of the client to a request and checks the answer.
func (client *cmsClient) send(t *testing.T, request *http.Request, want int, result any) {
	t.Helper()

	request.Header.Set("Origin", "http://127.0.0.1:5173")
	request.Header.Set("X-CSRF-Token", client.csrf)
	for name, value := range client.cookies {
		request.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	response, err := (&http.Client{Timeout: 15 * time.Second}).Do(request)
	require.NoError(t, err)
	defer func() { require.NoError(t, response.Body.Close()) }()
	var content bytes.Buffer
	_, err = content.ReadFrom(response.Body)
	require.NoError(t, err)
	require.Equal(t, want, response.StatusCode, "%s %s: %s", request.Method, request.URL.Path, content.String())
	requireContract(t, request, response, content.Bytes())
	for _, cookie := range response.Cookies() {
		client.cookies[cookie.Name] = cookie.Value
	}
	var token struct {
		CSRF string `json:"csrf_token"`
	}
	if json.Unmarshal(content.Bytes(), &token) == nil && token.CSRF != "" {
		client.csrf = token.CSRF
	}
	if result != nil {
		require.NoError(t, json.Unmarshal(content.Bytes(), result))
	}
}

func cmsPage(slug, title string) map[string]any {
	return map[string]any{
		"kind": "page", "content_key": slug, "locale": "en", "slug": slug, "path": "/" + slug, "title": title,
		"excerpt": "", "blocks": []any{map[string]any{"type": "text", "data": map[string]any{"text": title}}}, "seo": map[string]any{}, "geo": map[string]any{}, "aeo": map[string]any{},
	}
}

func (client *cmsClient) createPage(t *testing.T, slug string) cmsContent {
	t.Helper()

	var created cmsContent
	client.do(t, http.MethodPost, "/publishing/pages", cmsPage(slug, "Title"), http.StatusCreated, &created)
	return client.page(t, created.ContentID)
}

func (client *cmsClient) page(t *testing.T, contentID string) cmsContent {
	t.Helper()

	var content cmsContent
	client.do(t, http.MethodGet, "/publishing/pages/"+contentID+"?locale=en", nil, http.StatusOK, &content)
	return content
}

func (client *cmsClient) move(t *testing.T, contentID, action string) cmsContent {
	t.Helper()

	current := client.page(t, contentID)
	client.do(t, http.MethodPost, "/publishing/content/"+contentID+"/workflow", map[string]any{
		"translation_id": current.TranslationID, "locale_id": "en",
		"expected_version": current.TranslationVersion, "action": action,
	}, http.StatusOK, nil)
	return client.page(t, contentID)
}
