package app

import (
	"net/http"
	"testing"
	"time"

	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// TestRealAPIStoresAndDispatchesContentEvents follows a page through the HTTP
// API. The dispatcher that runs beside the API must pick up every event.
func TestRealAPIStoresAndDispatchesContentEvents(t *testing.T) {
	client, db := startCMS(t)

	page := client.createPage(t, "events")
	client.move(t, page.ContentID, "submit_review")
	require.Empty(t, storedEvents(t, db), "drafts are not announced")
	client.move(t, page.ContentID, "publish")
	client.move(t, page.ContentID, "archive")
	current := client.page(t, page.ContentID)
	client.do(t, http.MethodDelete, "/publishing/pages/"+page.ContentID, map[string]any{
		"translation_id": current.TranslationID, "locale_id": "en", "expected_version": current.TranslationVersion,
	}, http.StatusNoContent, nil)

	edited := client.createPage(t, "edited")
	client.move(t, edited.ContentID, "submit_review")
	current = client.move(t, edited.ContentID, "publish")
	change := cmsPage("edited", "New title")
	change["translation_id"], change["expected_version"] = current.TranslationID, current.TranslationVersion
	client.do(t, http.MethodPatch, "/publishing/pages/"+edited.ContentID, change, http.StatusOK, nil)
	client.move(t, edited.ContentID, "submit_review")
	client.move(t, edited.ContentID, "publish")

	require.Eventually(t, func() bool {
		for _, event := range storedEvents(t, db) {
			if event.State != "done" {
				return false
			}
		}
		return true
	}, 20*time.Second, 200*time.Millisecond, "the API does not dispatch its events")
	names := map[string][]string{}
	for _, event := range storedEvents(t, db) {
		names[event.SubjectID.String()] = append(names[event.SubjectID.String()], event.Name)
		require.Contains(t, event.Data, page.LocaleID, "a locale tag is resolved to its id")
	}
	require.Equal(t, map[string][]string{
		page.ContentID:   {events.ContentPublished, events.ContentUnpublished, events.ContentDeleted},
		edited.ContentID: {events.ContentPublished, events.ContentUnpublished, events.ContentPublished},
	}, names)
}

type storedEvent struct {
	Name      string        `gorm:"column:name"`
	SubjectID databaseid.ID `gorm:"column:subject_id"`
	State     string        `gorm:"column:state"`
	Data      string        `gorm:"column:data"`
}

func storedEvents(t *testing.T, db *gorm.DB) []storedEvent {
	t.Helper()

	var stored []storedEvent
	require.NoError(t, db.Table("outbox_events").Select("name, subject_id, state, data").
		Order("occurred_at, id").Scan(&stored).Error)
	return stored
}
