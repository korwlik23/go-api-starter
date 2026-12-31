package storage

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// The other tests answer S3 requests with a small fake. This one talks to a real
// S3 server, which also checks the request signatures. CI starts one; see README.
func TestS3ProviderAgainstARealServer(t *testing.T) {
	endpoint := os.Getenv("S3_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("S3_TEST_ENDPOINT is not set")
	}
	configuration := S3Config{
		Endpoint: endpoint, Region: "us-east-1", Bucket: "starter-test", UsePathStyle: true,
		AccessKey: os.Getenv("S3_TEST_ACCESS_KEY"), SecretKey: os.Getenv("S3_TEST_SECRET_KEY"),
	}
	provider, err := NewS3Provider(configuration)
	require.NoError(t, err)
	require.NoError(t, provider.Check(t.Context()))

	content := bytes.Repeat([]byte("ภาพ\x00\xff"), 200_000)
	stored, err := provider.Put(t.Context(), PutRequest{Body: bytes.NewReader(content), Size: int64(len(content))})
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.deleteKey(t.Context(), stored.Key) })
	info, err := provider.Stat(t.Context(), stored.Key)
	require.NoError(t, err)
	require.Equal(t, int64(len(content)), info.Size)
	require.False(t, info.ModTime.IsZero())

	reader, info, err := provider.Open(t.Context(), stored.Key)
	require.NoError(t, err)
	read, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.NoError(t, reader.Close())
	require.True(t, bytes.Equal(content, read))
	require.Equal(t, int64(len(content)), info.Size)

	require.NoError(t, provider.Delete(t.Context(), stored.Key))
	_, err = provider.Stat(t.Context(), stored.Key)
	require.ErrorIs(t, err, ErrObjectNotFound)
	_, _, err = provider.Open(t.Context(), stored.Key)
	require.ErrorIs(t, err, ErrObjectNotFound)
	require.NoError(t, provider.Delete(t.Context(), stored.Key), "deleting twice is fine")

	missing := configuration
	missing.Bucket = "starter-missing"
	provider, err = NewS3Provider(missing)
	require.NoError(t, err)
	require.Error(t, provider.Check(t.Context()))

	wrong := configuration
	wrong.SecretKey = "not-the-secret"
	provider, err = NewS3Provider(wrong)
	require.NoError(t, err)
	require.Error(t, provider.Check(t.Context()))
	_, err = provider.Put(t.Context(), PutRequest{Body: bytes.NewReader([]byte("x")), Size: 1})
	require.Error(t, err)
}
