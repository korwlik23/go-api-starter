package app

import (
	"net/http"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRealAPITakesScheduledContentDown(t *testing.T) {
	client, db := startCMS(t)
	window := client.scheduledPage(t, "window")
	missed := client.scheduledPage(t, "missed")
	renewed := client.scheduledPage(t, "renewed")
	now := time.Now().UTC()
	client.book(t, window, "window", now.Add(-time.Minute), now.Add(8*time.Second))
	client.book(t, missed, "missed", now.Add(-2*time.Minute), now.Add(-time.Minute))
	client.book(t, renewed, "renewed-1", now.Add(-time.Minute), now.Add(time.Hour))

	waitForSchedule(t, db, "window", "unpublish", "pending")
	require.Equal(t, "published", client.page(t, window.ContentID).ContentStatus)
	waitForSchedule(t, db, "window", "unpublish", "succeeded")
	require.Equal(t, "archived", client.page(t, window.ContentID).ContentStatus)
	waitForSchedule(t, db, "missed", "publish", "failed")
	require.Equal(t, "scheduled", client.page(t, missed.ContentID).ContentStatus, "content never appears after its end time")

	// A newer schedule decides when the same content comes down.
	waitForSchedule(t, db, "renewed-1", "unpublish", "pending")
	current := client.page(t, renewed.ContentID)
	change := cmsPage("renewed", "New title")
	change["translation_id"], change["expected_version"] = current.TranslationID, current.TranslationVersion
	client.do(t, http.MethodPatch, "/publishing/pages/"+renewed.ContentID, change, http.StatusOK, nil)
	client.move(t, renewed.ContentID, "submit_review")
	client.book(t, client.move(t, renewed.ContentID, "schedule"), "renewed-2", now.Add(-time.Minute), now.Add(2*time.Hour))
	waitForSchedule(t, db, "renewed-2", "unpublish", "pending")
	waitForSchedule(t, db, "renewed-1", "unpublish", "canceled")

	names := []string{}
	for _, event := range storedEvents(t, db) {
		if event.SubjectID.String() == window.ContentID {
			names = append(names, event.Name)
		}
	}
	require.Equal(t, []string{events.ContentPublished, events.ContentUnpublished}, names)
}

func (client *cmsClient) scheduledPage(t *testing.T, slug string) cmsContent {
	t.Helper()

	page := client.createPage(t, slug)
	client.move(t, page.ContentID, "submit_review")
	return client.move(t, page.ContentID, "schedule")
}

func (client *cmsClient) book(t *testing.T, page cmsContent, key string, publishAt, unpublishAt time.Time) {
	t.Helper()

	client.do(t, http.MethodPost, "/publishing/schedules", map[string]any{
		"translation_id": page.TranslationID, "expected_version": page.TranslationVersion,
		"publish_at": publishAt, "unpublish_at": unpublishAt, "idempotency_key": key,
	}, http.StatusCreated, nil)
}

func waitForSchedule(t *testing.T, db *gorm.DB, key, phase, state string) {
	t.Helper()

	var row struct{ Phase, State string }
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		require.NoError(t, db.Table("publication_schedules").Select("phase, state").
			Where("idempotency_key = ?", key).Scan(&row).Error)
		if row.Phase == phase && row.State == state {
			return
		}
	}
	require.Equal(t, phase+" "+state, row.Phase+" "+row.State, key)
}
