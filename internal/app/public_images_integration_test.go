package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func pngImage(t *testing.T) []byte {
	t.Helper()

	var file bytes.Buffer
	require.NoError(t, png.Encode(&file, image.NewGray(image.Rect(0, 0, 4, 3))))
	return file.Bytes()
}

// upload stores a file the way Admin does and returns the ID of its asset.
func (client *cmsClient) upload(t *testing.T, name, mimeType string, file []byte) string {
	t.Helper()

	sum := sha256.Sum256(file)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+client.address+"/api/v1/media/uploads", bytes.NewReader(file))
	require.NoError(t, err)
	request.Header.Set("Content-Type", mimeType)
	request.Header.Set("X-File-Name", name)
	request.Header.Set("X-Content-SHA256", hex.EncodeToString(sum[:]))
	var started struct {
		ID      string `json:"id"`
		Version int64  `json:"version"`
	}
	client.send(t, request, http.StatusCreated, &started)
	var asset struct {
		ID string `json:"id"`
	}
	client.do(t, http.MethodPost, "/media/uploads/"+started.ID+"/finalize", map[string]any{"expected_version": started.Version}, http.StatusOK, &asset)
	return asset.ID
}

func (client *cmsClient) visitImage(t *testing.T, translationID, assetID string) (int, []byte) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+client.address+"/api/v1/public/media/"+translationID+"/"+assetID, http.NoBody)
	require.NoError(t, err)
	response, err := (&http.Client{Timeout: 15 * time.Second}).Do(request)
	require.NoError(t, err)
	defer func() { require.NoError(t, response.Body.Close()) }()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return response.StatusCode, body
}

func TestVisitorsSeeAnImageOnlyWhileItsPageIsPublished(t *testing.T) {
	client, _ := startCMS(t)
	file := pngImage(t)
	shown, unused := client.upload(t, "shown.png", "image/png", file), client.upload(t, "unused.png", "image/png", append(file, 0))
	page := cmsPage("with-image", "Image")
	page["blocks"] = []any{map[string]any{"type": "image", "data": map[string]any{"asset_id": shown, "alt": "A test image"}}}
	var created cmsContent
	client.do(t, http.MethodPost, "/publishing/pages", page, http.StatusCreated, &created)
	translationID := client.page(t, created.ContentID).TranslationID

	status, _ := client.visitImage(t, translationID, shown)
	require.Equal(t, http.StatusNotFound, status, "a draft is private")

	client.move(t, created.ContentID, "submit_review")
	client.move(t, created.ContentID, "publish")
	status, body := client.visitImage(t, translationID, shown)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, file, body)
	status, _ = client.visitImage(t, translationID, unused)
	require.Equal(t, http.StatusNotFound, status, "the page does not show this image")
	status, _ = client.visitImage(t, "not-an-id", shown)
	require.Equal(t, http.StatusNotFound, status)

	client.move(t, created.ContentID, "archive")
	status, _ = client.visitImage(t, translationID, shown)
	require.Equal(t, http.StatusNotFound, status, "an archived page is private again")
}
