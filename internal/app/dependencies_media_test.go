package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestBuildMediaStorageUsesLocalDriverAndReadiness(t *testing.T) {
	store, readiness, err := buildMediaStorage(config.MediaConfig{
		StorageDriver: "local", StorageRoot: t.TempDir(),
	})
	require.NoError(t, err)
	require.NotNil(t, store)
	require.NotNil(t, readiness)
	require.NoError(t, readiness(context.Background()))
}

func TestBuildMediaStorageUsesS3AndChecksBucketReadiness(t *testing.T) {
	var checked bool
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodHead && request.URL.Path == "/private-bucket" {
			checked = true
			writer.WriteHeader(http.StatusOK)
			return
		}
		http.Error(writer, "unexpected request", http.StatusNotFound)
	}))
	t.Cleanup(server.Close)

	store, readiness, err := buildMediaStorage(config.MediaConfig{
		StorageDriver: "s3",
		S3: config.S3StorageConfig{
			Endpoint: server.URL, Region: "us-east-1", Bucket: "private-bucket",
			AccessKey: "fake-access-key", SecretKey: "fake-secret-key", UsePathStyle: true,
		},
	})
	require.NoError(t, err)
	require.NotNil(t, store)
	require.NotNil(t, readiness)
	require.NoError(t, readiness(context.Background()))
	require.True(t, checked)
}

func TestBuildMediaStorageRejectsUnknownDriver(t *testing.T) {
	_, _, err := buildMediaStorage(config.MediaConfig{StorageDriver: "unknown"})
	require.Error(t, err)
}
