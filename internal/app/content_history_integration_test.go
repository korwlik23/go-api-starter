package app

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

type historyItem struct {
	ID            string `json:"id"`
	SourceVersion int64  `json:"source_version"`
	ChangeSummary string `json:"change_summary"`
}

func (client *cmsClient) history(t *testing.T, content cmsContent) []historyItem {
	t.Helper()

	var page struct {
		Items []historyItem `json:"items"`
	}
	client.do(t, http.MethodGet, "/publishing/content/"+content.ContentID+"/revisions?translation_id="+url.QueryEscape(content.TranslationID), nil, http.StatusOK, &page)
	return page.Items
}

func (client *cmsClient) edit(t *testing.T, content cmsContent, slug, title, reason string, want int) cmsContent {
	t.Helper()

	current := client.page(t, content.ContentID)
	page := cmsPage(slug, title)
	page["translation_id"], page["expected_version"], page["change_summary"] = current.TranslationID, current.TranslationVersion, reason
	client.do(t, http.MethodPatch, "/publishing/pages/"+content.ContentID, page, want, nil)
	return client.page(t, content.ContentID)
}

func (client *cmsClient) restore(t *testing.T, content cmsContent, revisionID string, want int) cmsContent {
	t.Helper()

	current := client.page(t, content.ContentID)
	client.do(t, http.MethodPost, "/publishing/content/"+content.ContentID+"/revisions/"+revisionID+"/rollback", map[string]any{
		"translation_id": current.TranslationID, "locale_id": current.LocaleID,
		"expected_version": current.TranslationVersion, "change_summary": "Back to the first text",
	}, want, nil)
	return client.page(t, content.ContentID)
}

func TestEverySavedTextCanBeRestoredAndPreviewed(t *testing.T) {
	client, db := startCMS(t)
	page := client.createPage(t, "history")
	client.move(t, page.ContentID, "submit_review")
	client.move(t, page.ContentID, "publish")
	client.edit(t, page, "history", "Second", "New title", http.StatusOK)

	items := client.history(t, page)
	require.Len(t, items, 2, "status changes keep no copy of an unchanged text")
	require.Equal(t, "New title", items[0].ChangeSummary)

	restored := client.restore(t, page, items[1].ID, http.StatusOK)
	require.Equal(t, "Title", restored.Title)
	require.Equal(t, "draft", restored.TranslationStatus)
	items = client.history(t, page)
	require.Len(t, items, 3)
	require.Equal(t, "Back to the first text", items[0].ChangeSummary)

	var issued struct {
		Token string `json:"token"`
	}
	client.do(t, http.MethodPost, "/publishing/content/"+page.ContentID+"/preview", map[string]any{
		"translation_id": page.TranslationID, "revision_id": items[1].ID,
	}, http.StatusCreated, &issued)
	var preview struct {
		Snapshot struct {
			Title string `json:"title"`
		} `json:"snapshot"`
	}
	client.do(t, http.MethodPost, "/public/previews/exchange", map[string]any{"token": issued.Token}, http.StatusOK, &preview)
	require.Equal(t, "Second", preview.Snapshot.Title)
	client.do(t, http.MethodPost, "/public/previews/exchange", map[string]any{"token": issued.Token}, http.StatusNotFound, nil)

	require.NoError(t, db.Exec("DELETE FROM publishing_preview_tokens").Error)
	require.NoError(t, db.Exec("DELETE FROM content_revisions").Error)
	client.edit(t, page, "history", "Third", "", http.StatusOK)
	require.Len(t, client.history(t, page), 2, "the first edit also keeps the text from before history existed")
}

func TestAnAddressInUseIsRefusedPlainly(t *testing.T) {
	client, _ := startCMS(t)
	page := client.createPage(t, "moving")
	client.edit(t, page, "moved", "Moved", "", http.StatusOK)
	client.do(t, http.MethodPost, "/publishing/pages", cmsPage("moving", "Again"), http.StatusConflict, nil)

	taker := cmsPage("moving", "Taker")
	taker["content_key"] = "taker"
	client.do(t, http.MethodPost, "/publishing/pages", taker, http.StatusCreated, nil)
	client.edit(t, page, "moving", "Moved", "", http.StatusConflict)
	first := client.history(t, page)[1]
	client.restore(t, page, first.ID, http.StatusConflict)
}
