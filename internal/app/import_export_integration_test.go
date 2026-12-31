package app

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	transferdomain "github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/stretchr/testify/require"
)

type cmsTransfer struct {
	ID     string         `json:"id"`
	Status string         `json:"status"`
	Totals map[string]int `json:"totals"`
	Report []struct {
		Section string `json:"section"`
		Key     string `json:"key"`
		Outcome string `json:"outcome"`
		Note    string `json:"note"`
	} `json:"report"`
}

func (transfer cmsTransfer) outcome(section, key string) string {
	for _, item := range transfer.Report {
		if item.Section == section && item.Key == key {
			return item.Outcome + " " + item.Note
		}
	}
	return "missing"
}

func (client *cmsClient) export(t *testing.T) json.RawMessage {
	t.Helper()

	var started cmsTransfer
	client.do(t, http.MethodPost, "/import-export/exports", nil, http.StatusAccepted, &started)
	require.Eventually(t, func() bool {
		var list struct {
			Items []cmsTransfer `json:"items"`
		}
		client.do(t, http.MethodGet, "/import-export/exports", nil, http.StatusOK, &list)
		return list.Items[0].ID == started.ID && list.Items[0].Status == "done"
	}, 20*time.Second, 200*time.Millisecond)
	var bundle json.RawMessage
	client.do(t, http.MethodGet, "/import-export/exports/"+started.ID+"/bundle", nil, http.StatusOK, &bundle)
	return bundle
}

func (client *cmsClient) review(t *testing.T, bundle json.RawMessage) cmsTransfer {
	t.Helper()

	var review cmsTransfer
	client.do(t, http.MethodPost, "/import-export/imports", bundle, http.StatusCreated, &review)
	require.Equal(t, "reviewed", review.Status)
	return review
}

func (client *cmsClient) confirm(t *testing.T, id string, overwrite bool) (done cmsTransfer) {
	t.Helper()

	path := "/import-export/imports/" + id
	client.do(t, http.MethodPost, path+"/confirm", map[string]any{"overwrite": overwrite}, http.StatusAccepted, nil)
	client.do(t, http.MethodPost, path+"/confirm", map[string]any{"overwrite": overwrite}, http.StatusConflict, nil)
	require.Eventually(t, func() bool {
		client.do(t, http.MethodGet, path, nil, http.StatusOK, &done)
		return done.Status == "done"
	}, 20*time.Second, 200*time.Millisecond)
	return done
}

func TestContentAndSettingsMoveThroughAFile(t *testing.T) {
	client, db := startCMS(t, "import_export")
	remove := func() {
		// MariaDB refuses to delete parents and children together.
		require.NoError(t, db.Exec("UPDATE navigation_menu_items SET parent_id = NULL").Error)
		for _, table := range []string{
			"import_export_transfers", "content_taxonomy_terms", "taxonomies", "navigation_menu_items", "navigation_menus", "discoverability_redirects",
		} {
			require.NoError(t, db.Exec("DELETE FROM "+table).Error)
		}
	}
	remove()
	t.Cleanup(remove)

	page := client.createPage(t, "travel")
	client.move(t, page.ContentID, "submit_review")
	client.move(t, page.ContentID, "publish")
	thai := cmsPage("travel", "เที่ยว")
	thai["locale"], thai["content_id"] = "th", page.ContentID
	client.do(t, http.MethodPost, "/publishing/pages", thai, http.StatusCreated, nil)
	english := client.page(t, page.ContentID)
	client.do(t, http.MethodPost, "/navigation/menus", map[string]any{
		"locale_id": english.LocaleID, "key": "primary", "name": "Main", "enabled": true,
		"items": []any{map[string]any{
			"label": "Trips", "target_kind": "internal_path", "target": "/travel", "position": 0, "enabled": true,
			"children": []any{map[string]any{"label": "Deep", "target_kind": "content_key", "target": "travel", "position": 0, "enabled": true}},
		}},
	}, http.StatusCreated, nil)
	client.do(t, http.MethodPost, "/discoverability/redirects", map[string]any{
		"locale_id": english.LocaleID, "source_path": "/old", "destination_path": "/travel", "status_code": 301, "enabled": true,
	}, http.StatusCreated, nil)

	bundle := client.export(t)
	require.NotContains(t, string(bundle), page.ContentID, "a file has no IDs of this installation")
	require.NotContains(t, string(bundle), "password")
	same := client.review(t, bundle)
	require.Equal(t, map[string]int{"unchanged": len(same.Report)}, same.Totals)

	client.edit(t, page, "travel", "Changed here", "", http.StatusOK)
	kept := client.confirm(t, client.review(t, bundle).ID, false)
	require.Equal(t, "conflict ", kept.outcome("content", "travel (en)"))
	require.Equal(t, "Changed here", client.page(t, page.ContentID).Title)
	replaced := client.confirm(t, client.review(t, bundle).ID, true)
	require.Equal(t, "overwritten ", replaced.outcome("content", "travel (en)"))
	require.Equal(t, "Title", client.page(t, page.ContentID).Title)
	require.Equal(t, "Imported", client.history(t, page)[0].ChangeSummary)

	require.NoError(t, db.Exec("UPDATE navigation_menu_items SET parent_id = NULL").Error)
	for _, table := range []string{
		"publishing_preview_tokens", "content_revisions", "publication_schedules", "workflow_events", "content_translations", "content_items",
		"navigation_menu_items", "navigation_menus", "discoverability_redirects",
	} {
		require.NoError(t, db.Exec("DELETE FROM "+table).Error)
	}
	review := client.review(t, bundle)
	require.Equal(t, "create ", review.outcome("content", "travel (th)"))
	client.do(t, http.MethodGet, "/publishing/pages/"+page.ContentID+"?locale=en", nil, http.StatusNotFound, nil)
	client.confirm(t, review.ID, false)
	again := client.review(t, bundle)
	require.Equal(t, map[string]int{"unchanged": len(again.Report)}, again.Totals, "everything is back")
	var list struct {
		Items []cmsContent `json:"items"`
	}
	client.do(t, http.MethodGet, "/publishing/pages?locale=th&limit=10", nil, http.StatusOK, &list)
	require.Len(t, list.Items, 1)
	require.Equal(t, "draft", list.Items[0].TranslationStatus, "an import never publishes")
}

func sealedBundle(t *testing.T, data map[string][]any) json.RawMessage {
	t.Helper()

	sections := transferdomain.Sections{}
	for name, entries := range data {
		for _, entry := range entries {
			raw, err := json.Marshal(entry)
			require.NoError(t, err)
			sections[name] = append(sections[name], raw)
		}
	}
	content, _, err := transferdomain.Seal(sections, time.Now())
	require.NoError(t, err)
	return content
}

func TestAnImportRefusesBadFilesAndBlocksBadEntries(t *testing.T) {
	client, db := startCMS(t, "import_export")
	t.Cleanup(func() { require.NoError(t, db.Exec("DELETE FROM import_export_transfers").Error) })
	client.do(t, http.MethodPost, "/import-export/imports", map[string]any{"format": "other"}, http.StatusBadRequest, nil)
	client.createPage(t, "taken")

	entry := func(key, path string) map[string]any {
		return map[string]any{
			"kind": "page", "content_key": key, "locale": "en", "slug": key, "path": path, "title": key, "excerpt": "",
			"blocks": []any{map[string]any{"type": "text", "data": map[string]any{"text": key}}},
			"seo":    map[string]any{}, "geo": map[string]any{}, "aeo": map[string]any{}, "taxonomies": []string{},
		}
	}
	unknownLocale := entry("lost", "/lost")
	unknownLocale["locale"] = "de"
	withID := entry("sneaky", "/sneaky")
	withID["account_id"] = "018f1f64-7b2a-7c10-8bf2-3c40d5f67585"
	review := client.review(t, sealedBundle(t, map[string][]any{
		"content":  {entry("clash", "/taken"), entry("fine", "/fine"), unknownLocale, withID, entry("nul", "/nul\u0000")},
		"settings": {map[string]any{"key": "smtp.password", "value": "x"}},
		"users":    {map[string]any{"email": "x@example.test"}},
	}))
	require.Equal(t, "blocked locale_missing", review.outcome("content", "lost (de)"))
	require.Equal(t, 5, review.Totals["blocked"])

	done := client.confirm(t, review.ID, true)
	require.Equal(t, "blocked address_taken", done.outcome("content", "clash (en)"))
	require.Equal(t, "create ", done.outcome("content", "fine (en)"), "one bad entry does not stop the others")
}
