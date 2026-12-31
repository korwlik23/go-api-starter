package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type webhookDelivery struct {
	EventType string `json:"event_type"`
	State     string `json:"state"`
	Attempts  int    `json:"attempts"`
	Failure   string `json:"failure"`
}

// The receiver runs on this machine, so a real API must refuse to reach it. That
// proves the whole path from the event to the network guard.
func TestRealAPIQueuesWebhooksAndGuardsTheNetwork(t *testing.T) {
	var reached atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	defer receiver.Close()
	client, db := startCMS(t, "webhooks")
	require.NoError(t, db.Exec("DELETE FROM webhook_endpoints").Error)

	hook := map[string]any{
		"url": strings.Replace(receiver.URL, "127.0.0.1", "localhost", 1), "description": "Shop",
		"event_types": []string{"content.published"}, "enabled": true,
	}
	internal := map[string]any{"url": receiver.URL, "description": "", "event_types": []string{"content.published"}, "enabled": true}
	client.do(t, http.MethodPost, "/webhooks", internal, http.StatusBadRequest, nil)
	var created struct {
		Webhook struct {
			ID      string `json:"id"`
			Version int64  `json:"version"`
		} `json:"webhook"`
		Secret string `json:"secret"`
	}
	client.do(t, http.MethodPost, "/webhooks", hook, http.StatusCreated, &created)
	require.True(t, strings.HasPrefix(created.Secret, "whsec_"))
	var sealed []byte
	require.NoError(t, db.Raw("SELECT secret_ciphertext FROM webhook_endpoints").Row().Scan(&sealed))
	require.NotContains(t, string(sealed), created.Secret)

	page := client.createPage(t, "announced")
	client.move(t, page.ContentID, "submit_review")
	client.move(t, page.ContentID, "publish")
	path := "/webhooks/" + created.Webhook.ID
	client.do(t, http.MethodPost, path+"/test", nil, http.StatusAccepted, nil)

	log := map[string]webhookDelivery{}
	require.Eventually(t, func() bool {
		var body struct {
			Items []webhookDelivery `json:"items"`
		}
		client.do(t, http.MethodGet, path+"/deliveries", nil, http.StatusOK, &body)
		for _, item := range body.Items {
			log[item.EventType] = item
		}
		return log["content.published"].Attempts == 1 && log["content.published"].Failure != "" && log["webhook.test"].State == "failed"
	}, 25*time.Second, 300*time.Millisecond)
	require.Equal(t, webhookDelivery{EventType: "content.published", State: "pending", Attempts: 1, Failure: "address_not_allowed"}, log["content.published"])
	require.Equal(t, "address_not_allowed", log["webhook.test"].Failure)
	require.Zero(t, reached.Load())

	hook["enabled"], hook["expected_version"] = false, created.Webhook.Version
	client.do(t, http.MethodPut, path, hook, http.StatusOK, nil)
	client.do(t, http.MethodPut, path, hook, http.StatusConflict, nil)
	client.do(t, http.MethodPost, path+"/test", nil, http.StatusConflict, nil)
	limited := false
	for range webhookTestCapacity {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+client.address+"/api/v1"+path+"/test", nil)
		require.NoError(t, err)
		request.Header.Set("Origin", "http://127.0.0.1:5173")
		request.Header.Set("X-CSRF-Token", client.csrf)
		for name, value := range client.cookies {
			request.AddCookie(&http.Cookie{Name: name, Value: value})
		}
		response, err := http.DefaultClient.Do(request)
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		limited = limited || response.StatusCode == http.StatusTooManyRequests
	}
	require.True(t, limited, "test sends have their own rate limit")
	client.do(t, http.MethodDelete, path, nil, http.StatusNoContent, nil)
	client.do(t, http.MethodGet, path+"/deliveries", nil, http.StatusNotFound, nil)
	var left int64
	require.NoError(t, db.Table("webhook_deliveries").Count(&left).Error)
	require.Zero(t, left)
}
