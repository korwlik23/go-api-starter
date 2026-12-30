package redis

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestPingUsesThePasswordAndDatabase(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	server.RequireAuth("right")
	client := newTestClient(t, config.RedisConfig{
		Enabled: true, Address: server.Addr(), Password: "right", Database: 3,
	})

	require.NoError(t, client.Ping(context.Background()))
	require.NoError(t, client.Commands().Set(context.Background(), "key", "value", 0).Err())
	stored, err := server.DB(3).Get("key")
	require.NoError(t, err)
	require.Equal(t, "value", stored)
}

func TestPingReportsRejectedCredentialsWithoutEchoingThem(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	server.RequireAuth("right")
	for _, password := range []string{"", "wrong-secret"} {
		client := newTestClient(t, config.RedisConfig{
			Enabled: true, Address: server.Addr(), Password: password,
		})
		err := client.Ping(context.Background())
		require.ErrorIs(t, err, ErrAuthentication)
		require.NotContains(t, err.Error(), "secret")
	}
}

func TestPingRecoversWhenRedisComesBack(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	address := server.Addr()
	client := newTestClient(t, config.RedisConfig{Enabled: true, Address: address})
	require.NoError(t, client.Ping(context.Background()))

	server.Close()
	err := client.Ping(context.Background())
	require.ErrorIs(t, err, ErrUnavailable)
	require.NotContains(t, err.Error(), address)

	require.NoError(t, server.Restart())
	require.NoError(t, client.Ping(context.Background()))
}

func TestPingHonorsTheDeadlineWhenRedisHangs(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, config.RedisConfig{Enabled: true, Address: hangingServer(t)})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	startedAt := time.Now()
	require.ErrorIs(t, client.Ping(ctx), ErrUnavailable)
	require.Less(t, time.Since(startedAt), 500*time.Millisecond)
}

func TestNewClientRejectsUnusableConfiguration(t *testing.T) {
	t.Parallel()

	for _, cfg := range []config.RedisConfig{
		{Enabled: false, Address: "127.0.0.1:6379"},
		{Enabled: true, Address: ""},
	} {
		client, err := NewClient(cfg, "app")
		require.ErrorIs(t, err, ErrInvalidConfiguration)
		require.Nil(t, client)
	}
}

func TestKeysAreScopedToTheApp(t *testing.T) {
	t.Parallel()

	cfg := config.RedisConfig{Enabled: true, Address: "127.0.0.1:1"}
	shop, err := NewClient(cfg, "shop")
	require.NoError(t, err)
	t.Cleanup(func() { _ = shop.Close() })
	require.Equal(t, "shop:cache:index", shop.Key("cache:index"))

	nested, err := NewClient(cfg, "shop:cache")
	require.NoError(t, err)
	t.Cleanup(func() { _ = nested.Close() })
	require.NotEqual(t, shop.Key("cache:index"), nested.Key("index"))

	unnamed, err := NewClient(cfg, " ")
	require.ErrorIs(t, err, ErrInvalidConfiguration)
	require.Nil(t, unnamed)
}

func TestErrorHidesDriverDetail(t *testing.T) {
	t.Parallel()

	require.NoError(t, Error(nil))
	require.ErrorIs(t, Error(errors.New("dial tcp 10.0.0.1:6379: refused")), ErrUnavailable)
	require.NotContains(t, Error(errors.New("dial tcp 10.0.0.1:6379: refused")).Error(), "10.0.0.1")

	server := miniredis.RunT(t)
	client := newTestClient(t, config.RedisConfig{Enabled: true, Address: server.Addr()})
	server.SetError("OOM command not allowed for key private-key")
	rejected := Error(client.Commands().Set(context.Background(), "private-key", "x", 0).Err())
	require.ErrorIs(t, rejected, ErrRejected)
	require.Contains(t, rejected.Error(), "OOM")
	require.NotContains(t, rejected.Error(), "private-key")
}

func TestNilClientIsUnavailable(t *testing.T) {
	t.Parallel()

	var client *Client
	require.ErrorIs(t, client.Ping(context.Background()), ErrUnavailable)
	require.NoError(t, client.Close())
}

// The library logs plain text to the process stderr, so only a child process
// can observe that it stays silent.
func TestConnectionFailuresDoNotWriteUnstructuredLogs(t *testing.T) {
	t.Parallel()

	if os.Getenv("REDIS_LOG_CHILD") == "1" {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		address := listener.Addr().String()
		require.NoError(t, listener.Close())
		client := newTestClient(t, config.RedisConfig{Enabled: true, Address: address})
		require.ErrorIs(t, client.Ping(context.Background()), ErrUnavailable)
		return
	}
	command := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$") //nolint:gosec // re-runs this test binary
	command.Env = append(os.Environ(), "REDIS_LOG_CHILD=1")
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
	require.NotContains(t, string(output), "redis:")
}

func newTestClient(t *testing.T, cfg config.RedisConfig) *Client {
	t.Helper()
	client, err := NewClient(cfg, "app")
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// hangingServer accepts connections and never answers.
func hangingServer(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			defer connection.Close()
		}
	}()
	return listener.Addr().String()
}
