package app

import (
	"net/http"
	"testing"
	"time"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
)

// TestRealAPIPublishesScheduledContent needs no call after the schedule is
// created: the API itself must publish the page when its time comes.
func TestRealAPIPublishesScheduledContent(t *testing.T) {
	client, db := startCMS(t)

	// Two pages were being published when a worker stopped: one before and one
	// after its page was saved.
	book := func(slug string) (cmsContent, string) {
		page := client.createPage(t, slug)
		client.move(t, page.ContentID, "submit_review")
		page = client.move(t, page.ContentID, "schedule")
		var schedule struct {
			ID string `json:"id"`
		}
		client.do(t, http.MethodPost, "/publishing/schedules", map[string]any{
			"translation_id": page.TranslationID, "expected_version": page.TranslationVersion,
			"publish_at": time.Now().Add(time.Hour).UTC(), "idempotency_key": slug,
		}, http.StatusCreated, &schedule)
		return page, schedule.ID
	}
	due, _ := book("due")
	interrupted, _ := book("interrupted")
	saved, _ := book("saved")
	later, _ := book("later")
	client.move(t, saved.ContentID, "publish")

	past := time.Now().UTC().Add(-time.Minute)
	for key, values := range map[string]map[string]any{
		"due":         {"publish_at": past},
		"interrupted": {"publish_at": past, "state": publishingdomain.ScheduleLeased, "lease_until": past, "attempts": 1},
		"saved":       {"publish_at": past, "state": publishingdomain.ScheduleLeased, "lease_until": past, "attempts": 1},
	} {
		require.NoError(t, db.Table("publication_schedules").Where("idempotency_key = ?", key).Updates(values).Error)
	}

	states := func() map[string]string {
		var rows []struct{ IdempotencyKey, State string }
		require.NoError(t, db.Table("publication_schedules").Select("idempotency_key, state").Scan(&rows).Error)
		result := map[string]string{}
		for _, row := range rows {
			result[row.IdempotencyKey] = row.State
		}
		return result
	}
	want := map[string]string{"due": "succeeded", "interrupted": "succeeded", "saved": "succeeded", "later": "pending"}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) && states()["due"]+states()["interrupted"]+states()["saved"] != "succeededsucceededsucceeded" {
		time.Sleep(200 * time.Millisecond)
	}
	require.Equal(t, want, states())
	for _, page := range []cmsContent{due, interrupted, saved} {
		current := client.page(t, page.ContentID)
		require.Equal(t, "published", current.ContentStatus)
		require.Equal(t, page.TranslationVersion+1, current.TranslationVersion, "published once")
	}
	require.Equal(t, "scheduled", client.page(t, later.ContentID).ContentStatus)
	published := 0
	for _, event := range storedEvents(t, db) {
		if event.Name == events.ContentPublished {
			published++
		}
	}
	require.Equal(t, 3, published)
}
