package app

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	analyticsgorm "github.com/korwlik23/go-api-starter/internal/modules/analytics/adapters/gorm"
	"github.com/korwlik23/go-api-starter/internal/modules/analytics/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type analyticsBody struct {
	Total int64 `json:"total"`
	Days  []struct {
		Date  string `json:"date"`
		Views int64  `json:"views"`
	} `json:"days"`
	Pages []struct {
		Locale string `json:"locale"`
		Path   string `json:"path"`
		Views  int64  `json:"views"`
	} `json:"pages"`
}

func startAnalytics(t *testing.T) (*cmsClient, *gorm.DB) {
	t.Helper()

	client, db := startCMS(t, "analytics")
	clean := func() { require.NoError(t, db.Exec("DELETE FROM analytics_page_views").Error) }
	clean()
	t.Cleanup(clean)
	return client, db
}

// view sends a page view the way the site does: no session, a browser name.
func (client *cmsClient) view(t *testing.T, body, agent string) int {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+client.address+"/api/v1/public/analytics/views", strings.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", agent)
	response, err := (&http.Client{Timeout: 15 * time.Second}).Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	return response.StatusCode
}

func TestRealAPICountsViewsWithConsentAndStoresNothingAboutPeople(t *testing.T) {
	client, db := startAnalytics(t)
	const browser = "Mozilla/5.0 (iPhone) Version/19.0 Mobile/15E148 Safari/604.1"

	require.Equal(t, http.StatusNoContent, client.view(t, `{"consent":"granted","locale":"th","path":"/บริการ?email=a@b.c"}`, browser))
	require.Equal(t, http.StatusNoContent, client.view(t, `{"consent":"granted","locale":"th","path":"/บริการ/"}`, browser))
	require.Equal(t, http.StatusNoContent, client.view(t, `{"consent":"granted","locale":"en","path":"/"}`, browser))
	require.Equal(t, http.StatusNoContent, client.view(t, `{"consent":"granted","locale":"en","path":"/"}`, "Googlebot/2.1"))
	for _, refused := range []string{
		`{"consent":"denied","locale":"en","path":"/"}`, `{"locale":"en","path":"/"}`, `{"consent":"granted","locale":"xx","path":"/"}`,
		`{"consent":"granted","locale":"en","path":"about"}`, `not json`,
	} {
		require.Equal(t, http.StatusBadRequest, client.view(t, refused, browser), refused)
	}

	var report analyticsBody
	client.do(t, http.MethodGet, "/analytics/report?days=7", nil, http.StatusOK, &report)
	require.Equal(t, int64(3), report.Total)
	require.Len(t, report.Days, 7)
	require.Equal(t, time.Now().UTC().Format("2006-01-02"), report.Days[6].Date)
	require.Equal(t, int64(3), report.Days[6].Views)
	require.Len(t, report.Pages, 2)
	require.Equal(t, "/บริการ", report.Pages[0].Path)
	require.Equal(t, int64(2), report.Pages[0].Views)
	client.do(t, http.MethodGet, "/analytics/report?days=367", nil, http.StatusBadRequest, nil)

	columns, err := db.Migrator().ColumnTypes("analytics_page_views")
	require.NoError(t, err)
	names := make([]string, 0, len(columns))
	for _, column := range columns {
		names = append(names, column.Name())
	}
	require.ElementsMatch(t, []string{"account_id", "day", "locale", "path", "views"}, names)

	limited := false
	for range 80 {
		if client.view(t, `{"consent":"granted","locale":"en","path":"/"}`, browser) == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	require.True(t, limited, "page views have their own rate limit")
}

func TestPageViewTotalsSurviveConcurrencyLimitsAndRetention(t *testing.T) {
	_, db := startAnalytics(t)
	transactions, err := database.NewTransactionManager(db)
	require.NoError(t, err)
	views, err := analyticsgorm.NewViews(transactions)
	require.NoError(t, err)
	var owner struct {
		ID databaseid.ID `gorm:"column:id"`
	}
	require.NoError(t, db.Table("accounts").Select("id").Take(&owner).Error)
	account := owner.ID.String()
	today := time.Now().UTC().Truncate(24 * time.Hour)
	view := ports.View{AccountID: account, Day: today, Locale: "en", Path: "/a"}

	var group sync.WaitGroup
	failures := make(chan error, 40)
	for range 40 {
		group.Go(func() { failures <- views.Add(t.Context(), view, 2) })
	}
	group.Wait()
	close(failures)
	for failure := range failures {
		require.NoError(t, failure)
	}
	for _, path := range []string{"/b", "/c", "/d", "/A"} {
		view.Path = path
		require.NoError(t, views.Add(t.Context(), view, 2))
	}
	period := ports.Range{AccountID: account, From: today, To: today}
	pages, err := views.Pages(t.Context(), period, 10)
	require.NoError(t, err)
	require.Equal(t, []ports.PageTotal{{Locale: "en", Path: "/a", Views: 40}, {Locale: "en", Path: "*", Views: 3}, {Locale: "en", Path: "/b", Views: 1}}, pages)

	view.Day = today.AddDate(0, 0, -10)
	require.NoError(t, views.Add(t.Context(), view, 2))
	deleted, err := views.DeleteBefore(t.Context(), today, 100)
	require.NoError(t, err)
	require.Equal(t, int64(1), deleted)
	days, err := views.Days(t.Context(), ports.Range{AccountID: account, From: today.AddDate(0, 0, -20), To: today})
	require.NoError(t, err)
	require.Equal(t, int64(44), days[0].Views)
	require.Len(t, days, 1)
}
