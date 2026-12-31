package http

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	mediadomain "github.com/korwlik23/go-api-starter/internal/modules/media/domain"
	mediaports "github.com/korwlik23/go-api-starter/internal/modules/media/ports"
	"github.com/stretchr/testify/require"
)

type publicImagesFake struct{ err error }

func (fake publicImagesFake) Open(context.Context, string, string) (mediadomain.Asset, io.ReadCloser, error) {
	if fake.err != nil {
		return mediadomain.Asset{}, nil, fake.err
	}
	return mediadomain.Asset{MIMEType: "image/png", ByteSize: 5, SHA256: "abc"}, io.NopCloser(strings.NewReader("bytes")), nil
}

func getPublicImage(t *testing.T, fake publicImagesFake, etag string) *httptest.ResponseRecorder {
	t.Helper()
	handler, err := NewPublicImageHandler(fake)
	require.NoError(t, err)
	router := gin.New()
	router.GET("/public/media/:translation_id/:asset_id", handler.Get)
	request := httptest.NewRequest(http.MethodGet, "/public/media/t/a", nil)
	request.Header.Set("If-None-Match", etag)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestPublicImageIsServedAsAnInertImage(t *testing.T) {
	t.Parallel()

	response := getPublicImage(t, publicImagesFake{}, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "bytes", response.Body.String())
	require.Equal(t, "image/png", response.Header().Get("Content-Type"))
	require.Equal(t, "5", response.Header().Get("Content-Length"))
	require.Equal(t, "nosniff", response.Header().Get("X-Content-Type-Options"))
	require.Contains(t, response.Header().Get("Content-Security-Policy"), "default-src 'none'")
	require.Equal(t, "public, max-age=300", response.Header().Get("Cache-Control"))
	require.Equal(t, http.StatusNotModified, getPublicImage(t, publicImagesFake{}, response.Header().Get("ETag")).Code)
}

func TestPublicImageHidesWhyItIsMissing(t *testing.T) {
	t.Parallel()

	for err, status := range map[error]int{
		mediaports.ErrAssetNotFound: http.StatusNotFound, errors.New("s3: secret detail"): http.StatusInternalServerError,
	} {
		response := getPublicImage(t, publicImagesFake{err: err}, "")
		require.Equal(t, status, response.Code)
		require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
		require.NotContains(t, response.Body.String(), "secret")
	}
}
