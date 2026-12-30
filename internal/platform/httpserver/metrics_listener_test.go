package httpserver

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type runnerFunc func(context.Context) error

func (run runnerFunc) Run(ctx context.Context) error { return run(ctx) }

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()
	return listener.Addr().String()
}

func TestMetricsListenerRunsBesideTheAPI(t *testing.T) {
	t.Parallel()

	address := freeAddress(t)
	handler := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { _, _ = writer.Write([]byte("numbers")) })
	get := func(path string) (int, string, error) {
		client := http.Client{Timeout: time.Second}
		response, err := client.Get("http://" + address + path)
		if err != nil {
			return 0, "", err
		}
		defer func() { _ = response.Body.Close() }()
		body, err := io.ReadAll(response.Body)
		return response.StatusCode, string(body), err
	}
	stopped := errors.New("api stopped")
	server := WithMetrics(runnerFunc(func(context.Context) error {
		status, body, err := get("/metrics")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status)
		require.Equal(t, "numbers", body)
		status, _, err = get("/")
		require.NoError(t, err)
		require.Equal(t, http.StatusNotFound, status)
		return stopped
	}), address, handler)
	require.ErrorIs(t, server.Run(context.Background()), stopped)
	_, _, err := get("/metrics")
	require.Error(t, err, "the listener closes with the API")
}

func TestMetricsListenerFailsStartupWhenTheAddressIsTaken(t *testing.T) {
	t.Parallel()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()
	server := WithMetrics(runnerFunc(func(context.Context) error {
		t.Error("the API must not start")
		return nil
	}), listener.Addr().String(), http.NotFoundHandler())
	require.ErrorContains(t, server.Run(context.Background()), "metrics listener")
}
