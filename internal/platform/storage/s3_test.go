package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestS3ProviderStoresPrivateObjectsAndSupportsLifecycle(t *testing.T) {
	var mu sync.Mutex
	objects := make(map[string][]byte)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("x-amz-acl") != "" {
			t.Errorf("S3 request must not set a public ACL: %q", request.Header.Get("x-amz-acl"))
		}
		if request.URL.Path == "/private-bucket" && request.Method == http.MethodHead {
			writer.WriteHeader(http.StatusOK)
			return
		}
		key := strings.TrimPrefix(request.URL.Path, "/private-bucket/")
		switch request.Method {
		case http.MethodPut:
			body, err := io.ReadAll(request.Body)
			if err != nil {
				http.Error(writer, "read failed", http.StatusInternalServerError)
				return
			}
			mu.Lock()
			objects[key] = body
			mu.Unlock()
			writer.Header().Set("ETag", `"opaque"`)
			writer.WriteHeader(http.StatusOK)
		case http.MethodHead:
			mu.Lock()
			body, exists := objects[key]
			mu.Unlock()
			if !exists {
				http.Error(writer, "missing", http.StatusNotFound)
				return
			}
			writer.Header().Set("Content-Length", fmt.Sprint(len(body)))
			writer.Header().Set("Last-Modified", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).Format(http.TimeFormat))
			writer.WriteHeader(http.StatusOK)
		case http.MethodGet:
			mu.Lock()
			body, exists := objects[key]
			mu.Unlock()
			if !exists {
				http.Error(writer, "missing", http.StatusNotFound)
				return
			}
			writer.Header().Set("Last-Modified", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).Format(http.TimeFormat))
			_, _ = writer.Write(body)
		case http.MethodDelete:
			mu.Lock()
			delete(objects, key)
			mu.Unlock()
			writer.WriteHeader(http.StatusNoContent)
		default:
			http.Error(writer, "unexpected method", http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(server.Close)

	provider, err := NewS3Provider(S3Config{
		Endpoint: server.URL, Region: "us-east-1", Bucket: "private-bucket",
		AccessKey: "fake-access-key", SecretKey: "fake-secret-key", UsePathStyle: true,
	})
	require.NoError(t, err)
	require.NoError(t, provider.Check(context.Background()))

	want := []byte("private fixture payload")
	created, err := provider.Put(context.Background(), PutRequest{Body: strings.NewReader(string(want)), Size: int64(len(want))})
	require.NoError(t, err)
	require.Regexp(t, `^[0-9a-f]{32}\.blob$`, created.Key)
	require.Equal(t, int64(len(want)), created.Size)

	stat, err := provider.Stat(context.Background(), created.Key)
	require.NoError(t, err)
	require.Equal(t, created.Key, stat.Key)
	require.Equal(t, int64(len(want)), stat.Size)
	require.Equal(t, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), stat.ModTime)

	opened, info, err := provider.Open(context.Background(), created.Key)
	require.NoError(t, err)
	require.Equal(t, stat, info)
	body, err := io.ReadAll(opened)
	require.NoError(t, err)
	require.NoError(t, opened.Close())
	require.Equal(t, want, body)

	require.NoError(t, provider.Delete(context.Background(), created.Key))
	require.NoError(t, provider.Delete(context.Background(), created.Key))
	_, err = provider.Stat(context.Background(), created.Key)
	require.ErrorIs(t, err, ErrObjectNotFound)
	_, _, err = provider.Open(context.Background(), created.Key)
	require.ErrorIs(t, err, ErrObjectNotFound)
}

func TestS3ProviderRejectsUnsafeKeysWithoutRequests(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	provider, err := NewS3Provider(S3Config{
		Endpoint: server.URL, Region: "us-east-1", Bucket: "private-bucket",
		AccessKey: "fake-access-key", SecretKey: "fake-secret-key", UsePathStyle: true,
	})
	require.NoError(t, err)

	for _, key := range []string{"../escape.blob", "/absolute.blob", "folder/object.blob", "..\\escape.blob"} {
		_, err := provider.Stat(context.Background(), key)
		require.ErrorIs(t, err, ErrInvalidKey)
		_, _, err = provider.Open(context.Background(), key)
		require.ErrorIs(t, err, ErrInvalidKey)
		require.ErrorIs(t, provider.Delete(context.Background(), key), ErrInvalidKey)
	}
	require.Zero(t, requests)
}

func TestS3ProviderRequiresExplicitCredentialsAndContext(t *testing.T) {
	_, err := NewS3Provider(S3Config{Region: "us-east-1", Bucket: "bucket"})
	require.ErrorIs(t, err, ErrInvalidProvider)

	provider, err := NewS3Provider(S3Config{
		Region: "us-east-1", Bucket: "bucket", AccessKey: "access", SecretKey: "secret",
	})
	require.NoError(t, err)
	_, err = provider.Put(nil, PutRequest{Body: strings.NewReader("x"), Size: 1})
	require.ErrorIs(t, err, ErrInvalidContext)
}

func TestS3ProviderRejectsMismatchedSizeBeforeUploading(t *testing.T) {
	var putRequests int
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodPut {
			putRequests++
		}
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	provider, err := NewS3Provider(S3Config{
		Endpoint: server.URL, Region: "us-east-1", Bucket: "private-bucket",
		AccessKey: "fake-access-key", SecretKey: "fake-secret-key", UsePathStyle: true,
	})
	require.NoError(t, err)

	_, err = provider.Put(context.Background(), PutRequest{Body: strings.NewReader("short"), Size: 99})
	require.ErrorIs(t, err, ErrSizeMismatch)
	require.Zero(t, putRequests)
}
