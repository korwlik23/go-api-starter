package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func (client *cmsClient) inLocale(t *testing.T, contentID, locale string, want int) cmsContent {
	t.Helper()

	var content cmsContent
	client.do(t, http.MethodGet, "/publishing/pages/"+contentID+"?locale="+locale, nil, want, &content)
	return content
}

func (client *cmsClient) moveInLocale(t *testing.T, contentID, locale, action string) {
	t.Helper()

	current := client.inLocale(t, contentID, locale, http.StatusOK)
	client.do(t, http.MethodPost, "/publishing/content/"+contentID+"/workflow", map[string]any{
		"translation_id": current.TranslationID, "locale_id": locale,
		"expected_version": current.TranslationVersion, "action": action,
	}, http.StatusOK, nil)
}

func TestEachLanguageOfAContentIsPublishedOnItsOwn(t *testing.T) {
	client, _ := startCMS(t)
	page := client.createPage(t, "company")
	client.move(t, page.ContentID, "submit_review")
	client.move(t, page.ContentID, "publish")
	visible := func(locale, path string, want int) {
		t.Helper()
		client.do(t, http.MethodGet, "/public/content/"+locale+path, nil, want, nil)
	}
	visible("en", "/company", http.StatusOK)

	thai := cmsPage("company", "เกี่ยวกับเรา")
	thai["locale"], thai["content_id"] = "th", page.ContentID
	client.do(t, http.MethodPost, "/publishing/pages", thai, http.StatusCreated, nil)
	client.do(t, http.MethodPost, "/publishing/pages", thai, http.StatusConflict, nil)
	visible("en", "/company", http.StatusOK)
	visible("th", "/company", http.StatusNotFound)

	client.moveInLocale(t, page.ContentID, "th", "submit_review")
	client.moveInLocale(t, page.ContentID, "th", "publish")
	visible("th", "/company", http.StatusOK)

	client.edit(t, page, "company", "Changed", "", http.StatusOK)
	visible("en", "/company", http.StatusNotFound)
	visible("th", "/company", http.StatusOK)

	english := client.page(t, page.ContentID)
	client.do(t, http.MethodDelete, "/publishing/pages/"+page.ContentID, map[string]any{
		"translation_id": english.TranslationID, "locale_id": english.LocaleID, "expected_version": english.TranslationVersion,
	}, http.StatusNoContent, nil)
	client.inLocale(t, page.ContentID, "en", http.StatusNotFound)
	visible("th", "/company", http.StatusOK)

	again := cmsPage("company", "Back again")
	again["content_id"] = page.ContentID
	client.do(t, http.MethodPost, "/publishing/pages", again, http.StatusCreated, nil)
	require.Equal(t, "Back again", client.page(t, page.ContentID).Title)

	again["content_key"], again["locale"] = "other", "ja"
	client.do(t, http.MethodPost, "/publishing/pages", again, http.StatusNotFound, nil)
}
