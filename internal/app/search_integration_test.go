package app

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type searchBody struct {
	Items []struct {
		ContentID string `json:"content_id"`
		Status    string `json:"status"`
		Path      string `json:"path"`
		Title     string `json:"title"`
		Summary   string `json:"summary"`
	} `json:"items"`
	HasMore bool `json:"has_more"`
}

func (body searchBody) paths() []string {
	paths := []string{}
	for _, item := range body.Items {
		paths = append(paths, item.Path)
	}
	return paths
}

func (client *cmsClient) searchPublic(t *testing.T, query string) searchBody {
	t.Helper()
	var body searchBody
	client.do(t, http.MethodGet, "/public/search/en?"+query, nil, http.StatusOK, &body)
	return body
}

func (client *cmsClient) searchAdmin(t *testing.T, query string) searchBody {
	t.Helper()
	var body searchBody
	client.do(t, http.MethodGet, "/search/content?locale=en&"+query, nil, http.StatusOK, &body)
	return body
}

func (client *cmsClient) publishText(t *testing.T, slug, title, text string) cmsContent {
	t.Helper()
	page := cmsPage(slug, title)
	page["blocks"] = []any{map[string]any{"type": "text", "data": map[string]any{"text": text}}}
	var created cmsContent
	client.do(t, http.MethodPost, "/publishing/pages", page, http.StatusCreated, &created)
	client.move(t, created.ContentID, "submit_review")
	return client.move(t, created.ContentID, "publish")
}

func q(text string) string { return "q=" + url.QueryEscape(text) }

func TestRealAPIFindsThaiContentAndNeverShowsHiddenContent(t *testing.T) {
	client, db := startCMS(t, "search")
	house := client.publishText(t, "house", "รับสร้างบ้านเชียงใหม่", "ทีมช่างมืออาชีพ Loft Style")
	client.publishText(t, "garden", "จัดสวน", "ตกแต่งสวนหลังบ้าน 100% loft")
	client.publishText(t, "office", "ออกแบบสำนักงาน", "งานเร็ว")
	draft := client.createPage(t, "secret")
	require.NoError(t, db.Exec("UPDATE content_translations SET title = 'บ้านลับ', version = version + 1 WHERE path = '/secret'").Error)

	const wait, tick = 40 * time.Second, 300 * time.Millisecond
	require.Eventually(t, func() bool { return len(client.searchAdmin(t, q("บ้าน")).Items) == 3 }, wait, tick)

	// Title matches come first, and a word is found without spaces around it.
	require.Equal(t, []string{"/house", "/garden"}, client.searchPublic(t, q("บ้าน")).paths())
	require.Equal(t, []string{"/house"}, client.searchPublic(t, q("เชียงใหม่ LOFT")).paths())
	require.Equal(t, []string{"/garden"}, client.searchPublic(t, q("สวน loft")).paths())
	require.Equal(t, "ทีมช่างมืออาชีพ Loft Style", client.searchPublic(t, q("ช่าง")).Items[0].Summary)
	require.Equal(t, []string{"/house"}, client.searchPublic(t, q("างบ้")).paths(), "part of a word")
	require.Empty(t, client.searchPublic(t, q("ไม่มีคำนี้")).Items)
	require.Empty(t, client.searchPublic(t, q("bah")).Items)
	first := client.searchPublic(t, q("บ้าน")+"&limit=1")
	require.True(t, first.HasMore)
	require.Equal(t, []string{"/garden"}, client.searchPublic(t, q("บ้าน")+"&limit=1&offset=1").paths())
	var other searchBody
	client.do(t, http.MethodGet, "/public/search/th?"+q("บ้าน"), nil, http.StatusOK, &other)
	require.Empty(t, other.Items, "another language")

	// Characters that mean something in SQL are only text.
	for _, text := range []string{"บ%น", "' OR 1=1 --", "%%__", "\\"} {
		request, err := http.Get("http://" + client.address + "/api/v1/public/search/en?" + q(text))
		require.NoError(t, err)
		require.NoError(t, request.Body.Close())
		require.Contains(t, []int{http.StatusOK, http.StatusBadRequest}, request.StatusCode, text)
	}
	client.do(t, http.MethodGet, "/public/search/en?q=a", nil, http.StatusBadRequest, nil)
	client.do(t, http.MethodGet, "/public/search/xx?q=home", nil, http.StatusNotFound, nil)

	// Content that goes offline disappears at once, before the index knows.
	client.move(t, house.ContentID, "archive")
	require.Equal(t, []string{"/garden"}, client.searchPublic(t, q("บ้าน")).paths())
	require.Contains(t, client.searchAdmin(t, q("เชียงใหม่")).paths(), "/house")
	require.NoError(t, db.Exec("UPDATE content_items SET deleted_at = updated_at WHERE content_key = 'garden'").Error)
	require.Empty(t, client.searchPublic(t, q("บ้าน")).Items)
	require.NotContains(t, client.searchAdmin(t, q("บ้าน")).paths(), "/garden")
	require.NotEmpty(t, draft.ContentID)

	// The index forgets deleted content and can be built again.
	type status struct{ Translations, Indexed int64 }
	documents := func() (count int64) {
		require.NoError(t, db.Table("search_documents").Count(&count).Error)
		return count
	}
	require.Eventually(t, func() bool { return documents() == 3 }, wait, tick)
	var rebuilding status
	client.do(t, http.MethodPost, "/search/index/rebuild", nil, http.StatusAccepted, &rebuilding)
	require.Equal(t, int64(3), rebuilding.Translations)
	require.NotEmpty(t, client.searchAdmin(t, q("เชียงใหม่")).Items, "searches keep working")
	require.Eventually(t, func() bool {
		var now status
		client.do(t, http.MethodGet, "/search/index", nil, http.StatusOK, &now)
		return now == status{Translations: 3, Indexed: 3}
	}, wait, tick)
	var audited int64
	require.NoError(t, db.Table("audit_events").Where("action = ?", "search.index.rebuild").Count(&audited).Error)
	require.Positive(t, audited)

	limited := false
	for range publicSearchCapacity + 1 {
		response, err := http.Get("http://" + client.address + "/api/v1/public/search/en?q=home")
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		if limited = response.StatusCode == http.StatusTooManyRequests; limited {
			break
		}
	}
	require.True(t, limited, "public searches have their own rate limit")
}
